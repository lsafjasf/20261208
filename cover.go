package coursecover

import (
	"sort"
	"strings"
	"time"
)

// MatchMode selects the matching rule. Strict compares id AND version
// item by item; IDOnly reproduces the legacy behavior that produces a
// false-complete matrix after an objective revision.
type MatchMode string

const (
	ModeStrict MatchMode = "strict"
	ModeIDOnly MatchMode = "id-only"
)

// ObjectiveCoverage is one matrix row for a current objective.
type ObjectiveCoverage struct {
	Objective         Key             `json:"objective"`
	Title             string          `json:"title"`
	RawStatus         string          `json:"raw_status"`       // covered | gap | needs-evidence
	EffectiveStatus   string          `json:"effective_status"` // covered | gap | needs-evidence | exempted
	Reason            string          `json:"reason,omitempty"`
	Cause             string          `json:"cause,omitempty"` // no-reference | version-mismatch | evidence-required
	ExactActivities   []ActivityCover `json:"exact_activities"`
	StaleRefs         []RefIssue      `json:"stale_refs,omitempty"`
	ReferenceVersions []string        `json:"reference_versions,omitempty"`
	EvidenceComplete  bool            `json:"evidence_complete"`
	ExemptionIDs      []string        `json:"exemption_ids,omitempty"`
	CandidateIDs      []string        `json:"candidate_ids,omitempty"`
}

// ActivityCover summarizes one activity aligned to the objective.
type ActivityCover struct {
	ActivityID      string   `json:"activity_id"`
	ActivityVersion string   `json:"activity_version"`
	Title           string   `json:"title"`
	Status          string   `json:"status"`
	AssessmentIDs   []string `json:"assessment_ids"`
	EvidenceCount   int      `json:"evidence_count"`
	HasEvidence     bool     `json:"has_evidence"`
}

// RefIssue describes an activity reference that does not exactly match.
type RefIssue struct {
	ActivityID      string `json:"activity_id"`
	ActivityVersion string `json:"activity_version"`
	Ref             Key    `json:"ref"`
}

// MissingItem is a current objective without valid evidence-backed
// strict coverage.
type MissingItem struct {
	Objective    Key      `json:"objective"`
	Title        string   `json:"title"`
	Kind         string   `json:"kind"` // no-exact-activity | evidence-required
	Cause        string   `json:"cause"`
	Reason       string   `json:"reason"`
	Activities   []string `json:"related_activities,omitempty"`
	CandidateIDs []string `json:"candidate_ids,omitempty"`
	ExemptionID  string   `json:"exemption_id,omitempty"`
}

// ExtraItem is an activity reference to an objective id that no longer
// exists in the current registry (removed or renumbered).
type ExtraItem struct {
	ActivityID      string `json:"activity_id"`
	ActivityVersion string `json:"activity_version"`
	Ref             Key    `json:"ref"`
	Kind            string `json:"kind"`
	Reason          string `json:"reason"`
}

// ConflictItem is a same-id reference carrying a stale/divergent version.
type ConflictItem struct {
	ActivityID      string   `json:"activity_id"`
	ActivityVersion string   `json:"activity_version"`
	Ref             Key      `json:"ref"`
	Current         Key      `json:"current"`
	Kind            string   `json:"kind"`
	Split           bool     `json:"split"`
	OtherVersions   []string `json:"other_versions,omitempty"`
	Reason          string   `json:"reason"`
	ExemptionID     string   `json:"exemption_id,omitempty"`
}

// GateResult is the verify gate. Exemptions are acknowledged here but
// the raw Missing/Extra/Conflict lists are never mutated.
type GateResult struct {
	OK                      bool     `json:"ok"`
	CoverageBlockers        []string `json:"coverage_blockers,omitempty"`
	OrphanRefs              []string `json:"orphan_refs,omitempty"`
	UnacknowledgedConflicts []string `json:"unacknowledged_conflicts,omitempty"`
	AcknowledgedExemptions  []string `json:"acknowledged_exemptions,omitempty"`
}

// Summary counts the matrix outcome.
type Summary struct {
	Objectives        int `json:"objectives"`
	RawCovered        int `json:"raw_covered"`
	NeedsEvidence     int `json:"needs_evidence"`
	Gap               int `json:"gap"`
	Exempted          int `json:"exempted"`
	MissingCount      int `json:"missing"`
	ExtraCount        int `json:"extra"`
	ConflictCount     int `json:"conflicts"`
	RetiredActivities int `json:"retired_activities"`
	Blocking          int `json:"blocking"`
}

// Report is the full coverage matrix plus the three diff lists.
type Report struct {
	CourseID    string              `json:"course_id,omitempty"`
	CourseTitle string              `json:"course_title,omitempty"`
	GeneratedAt string              `json:"generated_at"`
	Matching    string              `json:"matching"`
	MatchMode   MatchMode           `json:"match_mode"`
	Objectives  []ObjectiveCoverage `json:"objectives"`
	Missing     []MissingItem       `json:"missing"`
	Extra       []ExtraItem         `json:"extra"`
	Conflicts   []ConflictItem      `json:"conflicts"`
	Exemptions  []Exemption         `json:"exemptions_applied,omitempty"`
	Retired     []string            `json:"retired_activities,omitempty"`
	Summary     Summary             `json:"summary"`
	Gate        GateResult          `json:"gate"`
}

const (
	StatusCovered       = "covered"
	StatusGap           = "gap"
	StatusNeedsEvidence = "needs-evidence"
	StatusExempted      = "exempted"
)

// BuildReport computes the matrix and the missing/extra/conflict lists.
// now is injectable so tests and commands share deterministic semantics.
func BuildReport(ds *Dataset, now time.Time, mode MatchMode) *Report {
	if mode == "" {
		mode = ModeStrict
	}
	report := &Report{
		CourseID:    ds.CourseID,
		CourseTitle: ds.CourseTitle,
		GeneratedAt: now.UTC().Format(time.RFC3339),
		MatchMode:   mode,
		Matching:    "objective_id@version exact (item-by-item)",
		Objectives:  []ObjectiveCoverage{},
		Missing:     []MissingItem{},
		Extra:       []ExtraItem{},
		Conflicts:   []ConflictItem{},
		Retired:     []string{},
	}
	if mode == ModeIDOnly {
		report.Matching = "objective_id only (legacy, ignores version)"
	}

	active := ds.ActiveActivities()
	report.Retired = retiredIDs(ds.Activities)

	// Reference version index per objective id (all active refs).
	versionsByID := map[string]map[string][]string{}
	for _, a := range active {
		for _, r := range a.ObjectiveRefs {
			if versionsByID[r.ObjectiveID] == nil {
				versionsByID[r.ObjectiveID] = map[string][]string{}
			}
			versionsByID[r.ObjectiveID][r.Version] = append(versionsByID[r.ObjectiveID][r.Version], a.ID)
		}
	}

	for _, obj := range ds.Objectives {
		row := ObjectiveCoverage{
			Objective:       obj.Key(),
			Title:           obj.Title,
			ExactActivities: []ActivityCover{},
		}
		row.ReferenceVersions = sortedVersionList(versionsByID[obj.ID])

		var matched []Activity
		for _, a := range active {
			for _, r := range a.ObjectiveRefs {
				if refMatches(r, obj, mode) {
					matched = append(matched, a)
					break
				}
				if mode == ModeStrict && r.ObjectiveID == obj.ID && !r.Key().Equal(obj.Key()) {
					row.StaleRefs = append(row.StaleRefs, RefIssue{
						ActivityID: a.ID, ActivityVersion: a.Version, Ref: r.Key(),
					})
				}
			}
		}
		row.StaleRefs = dedupRefIssues(row.StaleRefs)
		sort.SliceStable(matched, func(i, j int) bool { return matched[i].ID < matched[j].ID })

		evidenceComplete := false
		for _, a := range matched {
			ac := ActivityCover{
				ActivityID: a.ID, ActivityVersion: a.Version, Title: a.Title, Status: a.Status,
				AssessmentIDs: assessmentIDs(ds, a.ID),
				EvidenceCount: ds.EvidenceCountForActivity(a.ID),
				HasEvidence:   ds.HasActivityEvidence(a.ID),
			}
			if ac.HasEvidence {
				evidenceComplete = true
			}
			row.ExactActivities = append(row.ExactActivities, ac)
		}
		row.EvidenceComplete = evidenceComplete

		switch {
		case len(matched) == 0:
			row.RawStatus = StatusGap
			row.Cause = causeForNoMatch(obj, row.StaleRefs, active)
			row.Reason = gapReason(obj, row.Cause)
		case !evidenceComplete:
			row.RawStatus = StatusNeedsEvidence
			row.Cause = "evidence-required"
			row.Reason = "存在逐项匹配的活动，但关联评估没有任何证据；无证据的覆盖不可自动通过。"
		default:
			row.RawStatus = StatusCovered
			row.Reason = "标识与版本逐项匹配，且评估证据齐全。"
		}

		if row.RawStatus != StatusCovered {
			item := MissingItem{
				Objective: row.Objective, Title: row.Title,
				Kind:  map[bool]string{true: "evidence-required"}[row.RawStatus == StatusNeedsEvidence],
				Cause: row.Cause, Reason: row.Reason,
			}
			if row.RawStatus == StatusNeedsEvidence {
				item.Kind = "evidence-required"
				for _, ac := range row.ExactActivities {
					item.Activities = append(item.Activities, ac.ActivityID)
				}
			} else {
				item.Kind = "no-exact-activity"
				for _, ri := range row.StaleRefs {
					item.Activities = append(item.Activities, ri.ActivityID)
				}
				if len(item.Activities) == 0 {
					for _, a := range active {
						for _, r := range a.ObjectiveRefs {
							if r.ObjectiveID == obj.ID {
								item.Activities = append(item.Activities, a.ID)
							}
						}
					}
				}
			}
			item.Activities = dedupStrings(item.Activities)
			item.CandidateIDs = candidateIDsFor(ds.Candidates, obj.Key())
			row.CandidateIDs = item.CandidateIDs

			if ex, ok := FindExemption(ds.Exemptions, obj, item.Kind, row.Cause, now); ok {
				item.ExemptionID = ex.ID
				row.ExemptionIDs = append(row.ExemptionIDs, ex.ID)
				row.EffectiveStatus = StatusExempted
				report.Exemptions = append(report.Exemptions, ex)
			} else {
				row.EffectiveStatus = row.RawStatus
			}
			report.Missing = append(report.Missing, item)
		} else {
			row.EffectiveStatus = StatusCovered
		}
		report.Objectives = append(report.Objectives, row)
	}

	// Extra + conflict lists from every active reference.
	for _, a := range active {
		for _, r := range a.ObjectiveRefs {
			obj, exists := ds.ObjectiveByID(r.ObjectiveID)
			switch {
			case !exists:
				report.Extra = append(report.Extra, ExtraItem{
					ActivityID: a.ID, ActivityVersion: a.Version, Ref: r.Key(), Kind: "unknown-objective",
					Reason: "引用的目标标识在当前目标注册表中不存在（已删除或重编号）；该引用是多余项，不能计入覆盖。",
				})
			case mode == ModeStrict && !r.Key().Equal(obj.Key()):
				versions := versionsByID[obj.ID]
				other := map[string]bool{}
				for v := range versions {
					if v != r.Version {
						other[v] = true
					}
				}
				c := ConflictItem{
					ActivityID: a.ID, ActivityVersion: a.Version, Ref: r.Key(), Current: obj.Key(),
					Kind: "version-mismatch", Split: len(other) > 0,
					Reason: "目标标识相同但活动沿用旧版本标识；仅按 ID 匹配会把它误判为已覆盖（虚假完整）。",
				}
				for v := range other {
					c.OtherVersions = append(c.OtherVersions, v)
				}
				sort.Strings(c.OtherVersions)
				if ex, ok := FindExemption(ds.Exemptions, obj, "version-mismatch", "version-mismatch", now); ok {
					c.ExemptionID = ex.ID
				} else if ex, ok := FindExemption(ds.Exemptions, obj, "", "", now); ok {
					c.ExemptionID = ex.ID
				}
				report.Conflicts = append(report.Conflicts, c)
			}
		}
	}

	sort.SliceStable(report.Missing, func(i, j int) bool {
		return report.Missing[i].Objective.String() < report.Missing[j].Objective.String()
	})
	sort.SliceStable(report.Extra, func(i, j int) bool { return report.Extra[i].Ref.String() < report.Extra[j].Ref.String() })
	sort.SliceStable(report.Conflicts, func(i, j int) bool {
		if report.Conflicts[i].Current.String() != report.Conflicts[j].Current.String() {
			return report.Conflicts[i].Current.String() < report.Conflicts[j].Current.String()
		}
		return report.Conflicts[i].ActivityID < report.Conflicts[j].ActivityID
	})

	report.Gate = EvaluateGate(report, ds.Exemptions, now)
	report.Summary = summarize(report)
	return report
}

func refMatches(r ObjectiveRef, obj Objective, mode MatchMode) bool {
	if mode == ModeIDOnly {
		return r.ObjectiveID == obj.ID
	}
	return r.Key().Equal(obj.Key())
}

func causeForNoMatch(obj Objective, stale []RefIssue, active []Activity) string {
	if len(stale) > 0 {
		return "version-mismatch"
	}
	for _, a := range active {
		for _, r := range a.ObjectiveRefs {
			if r.ObjectiveID == obj.ID {
				return "version-mismatch"
			}
		}
	}
	return "no-reference"
}

func gapReason(obj Objective, cause string) string {
	switch cause {
	case "version-mismatch":
		return "没有活动逐项匹配 " + obj.Key().String() + "；存在同标识旧版本引用，严格匹配下覆盖不成立。"
	case "no-reference":
		return "没有任何活动引用当前目标标识 " + obj.Key().String() + "。"
	default:
		return "缺少与 " + obj.Key().String() + " 逐项匹配且带证据的活动。"
	}
}

// FindExemption returns a valid, non-expired exemption covering the
// given objective gap/issue. Blank IssueKind/Cause matches any issue.
func FindExemption(exemptions []Exemption, obj Objective, kind, cause string, now time.Time) (Exemption, bool) {
	var best Exemption
	found := false
	for _, e := range exemptions {
		if e.ObjectiveID != obj.ID {
			continue
		}
		if e.ObjectiveVersion != "" && e.ObjectiveVersion != obj.Version {
			continue
		}
		if !exemptionActive(e, now) {
			continue
		}
		if e.IssueKind != "" && e.IssueKind != kind && e.IssueKind != cause {
			continue
		}
		// Prefer the most recently created matching exemption.
		if !found || e.CreatedAt > best.CreatedAt {
			best, found = e, true
		}
	}
	return best, found
}

func exemptionActive(e Exemption, now time.Time) bool {
	if strings.TrimSpace(e.ExpiresAt) == "" {
		return true
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, e.ExpiresAt); err == nil {
			return now.Before(t) || now.Equal(t)
		}
	}
	return true
}

// EvaluateGate decides whether the coverage gate is clear. Exempted gaps
// are acknowledged; orphan refs and unacknowledged conflicts still block.
func EvaluateGate(r *Report, exemptions []Exemption, now time.Time) GateResult {
	g := GateResult{OK: true}
	for _, row := range r.Objectives {
		if row.EffectiveStatus == StatusGap || row.EffectiveStatus == StatusNeedsEvidence {
			g.CoverageBlockers = append(g.CoverageBlockers, row.Objective.String())
			g.OK = false
		}
		for _, id := range row.ExemptionIDs {
			g.AcknowledgedExemptions = append(g.AcknowledgedExemptions, id)
		}
	}
	for _, e := range r.Extra {
		g.OrphanRefs = append(g.OrphanRefs, e.ActivityID+"->"+e.Ref.String())
		g.OK = false
	}
	for _, c := range r.Conflicts {
		if c.ExemptionID == "" {
			g.UnacknowledgedConflicts = append(g.UnacknowledgedConflicts, c.ActivityID+"->"+c.Ref.String())
			g.OK = false
		}
	}
	sort.Strings(g.CoverageBlockers)
	sort.Strings(g.OrphanRefs)
	sort.Strings(g.UnacknowledgedConflicts)
	g.AcknowledgedExemptions = dedupStrings(g.AcknowledgedExemptions)
	_ = exemptions
	_ = now
	return g
}

func summarize(r *Report) Summary {
	s := Summary{
		Objectives:        len(r.Objectives),
		MissingCount:      len(r.Missing),
		ExtraCount:        len(r.Extra),
		ConflictCount:     len(r.Conflicts),
		RetiredActivities: len(r.Retired),
	}
	for _, row := range r.Objectives {
		switch row.RawStatus {
		case StatusCovered:
			s.RawCovered++
		case StatusNeedsEvidence:
			s.NeedsEvidence++
		case StatusGap:
			s.Gap++
		}
		if row.EffectiveStatus == StatusExempted {
			s.Exempted++
		}
	}
	s.Blocking = len(r.Gate.CoverageBlockers) + len(r.Gate.OrphanRefs) + len(r.Gate.UnacknowledgedConflicts)
	return s
}

func assessmentIDs(ds *Dataset, activityID string) []string {
	as := ds.AssessmentsForActivity(activityID)
	ids := make([]string, 0, len(as))
	for _, a := range as {
		ids = append(ids, a.ID)
	}
	return ids
}

func candidateIDsFor(cs []Candidate, key Key) []string {
	var ids []string
	for _, c := range cs {
		if c.ObjectiveKey().Equal(key) {
			ids = append(ids, c.ID)
		}
	}
	sort.Strings(ids)
	return ids
}

func retiredIDs(activities []Activity) []string {
	var ids []string
	for _, a := range activities {
		if a.IsRetired() {
			ids = append(ids, a.ID)
		}
	}
	sort.Strings(ids)
	return ids
}

func sortedVersionList(m map[string][]string) []string {
	seen := map[string]bool{}
	var out []string
	for v := range m {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

func dedupRefIssues(in []RefIssue) []RefIssue {
	seen := map[string]bool{}
	var out []RefIssue
	for _, ri := range in {
		k := ri.ActivityID + "|" + ri.Ref.String()
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, ri)
	}
	return out
}

func dedupStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}
