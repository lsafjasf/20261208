package coursecover

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// RefChange is a proposed single-reference correction on an activity,
// e.g. retarget ACT-07's OBJ-05@v1 to OBJ-05@v2.
type RefChange struct {
	From Key
	To   Key
}

// RefImpact is the fan-out analysis for one objective reference of an
// activity.
type RefImpact struct {
	Ref             Key            `json:"ref"`
	State           string         `json:"state"` // exact | version-mismatch | unknown-objective
	Current         *Key           `json:"current,omitempty"`
	ObjectiveTitle  string         `json:"objective_title,omitempty"`
	ObjectiveStatus string         `json:"objective_status,omitempty"`
	AssessmentIDs   []string       `json:"assessment_ids"`
	EvidenceCount   int            `json:"evidence_count"`
	HasEvidence     bool           `json:"has_evidence"`
	ChangePreview   *ChangePreview `json:"change_preview,omitempty"`
}

// ChangePreview predicts the effect of applying RefChange to this ref.
type ChangePreview struct {
	From        Key    `json:"from"`
	To          Key    `json:"to"`
	BeforeState string `json:"before_state"`
	AfterState  string `json:"after_state"`
	Fixed       bool   `json:"fixed"`
	Breaks      bool   `json:"breaks"`
	Note        string `json:"note"`
}

// ImpactReport answers: an activity is jointly referenced by several
// objectives; before changing one identifier, check every other
// objective and the shared assessment evidence.
type ImpactReport struct {
	Activity        Activity    `json:"activity"`
	Shared          bool        `json:"shared"`
	ReferenceCount  int         `json:"reference_count"`
	RefImpacts      []RefImpact `json:"ref_impacts"`
	AssessmentIDs   []string    `json:"assessment_ids"`
	EvidenceCount   int         `json:"evidence_count"`
	HasEvidence     bool        `json:"has_evidence"`
	OtherObjectives []Key       `json:"other_objectives_checked"`
	ChangeApplied   bool        `json:"change_previewed"`
	CrossCheck      []string    `json:"cross_check"`
}

// Impact builds the fan-out report for one activity. The change is a
// preview only; data is not mutated here.
func Impact(ds *Dataset, now time.Time, activityID string, change *RefChange) (*ImpactReport, error) {
	activity, ok := ds.ActivityByID(activityID)
	if !ok {
		return nil, fmt.Errorf("活动 %q 不存在", activityID)
	}
	strict := BuildReport(ds, now, ModeStrict)
	statusByKey := map[string]ObjectiveCoverage{}
	for _, row := range strict.Objectives {
		statusByKey[row.Objective.String()] = row
	}

	impact := &ImpactReport{
		Activity:        activity,
		Shared:          len(activity.ObjectiveRefs) > 1,
		ReferenceCount:  len(activity.ObjectiveRefs),
		RefImpacts:      []RefImpact{},
		OtherObjectives: []Key{},
		CrossCheck:      []string{},
		AssessmentIDs:   assessmentIDs(ds, activity.ID),
		EvidenceCount:   ds.EvidenceCountForActivity(activity.ID),
		HasEvidence:     ds.HasActivityEvidence(activity.ID),
	}
	for _, r := range activity.ObjectiveRefs {
		ri := RefImpact{
			Ref:           r.Key(),
			AssessmentIDs: impact.AssessmentIDs,
			EvidenceCount: impact.EvidenceCount,
			HasEvidence:   impact.HasEvidence,
		}
		obj, exists := ds.ObjectiveByID(r.ObjectiveID)
		switch {
		case !exists:
			ri.State = "unknown-objective"
		case r.Key().Equal(obj.Key()):
			ri.State = "exact"
			cur := obj.Key()
			ri.Current = &cur
			ri.ObjectiveTitle = obj.Title
		default:
			ri.State = "version-mismatch"
			cur := obj.Key()
			ri.Current = &cur
			ri.ObjectiveTitle = obj.Title
		}
		if row, ok := statusByKey[obj.Key().String()]; ok {
			ri.ObjectiveStatus = row.EffectiveStatus + " (raw=" + row.RawStatus + ")"
		} else if exists {
			ri.ObjectiveStatus = "registry"
		}

		if change != nil && changeMatchesRef(*change, r) {
			ri.ChangePreview = previewChange(ds, r, *change)
		}
		impact.RefImpacts = append(impact.RefImpacts, ri)
	}

	// Cross-check: every OTHER objective co-referenced by the same
	// activity must be re-checked together with the shared evidence.
	if change != nil {
		impact.ChangeApplied = true
		targetID := change.From.ID
		for _, r := range activity.ObjectiveRefs {
			if r.ObjectiveID == targetID && r.Key().Equal(change.From) {
				continue
			}
			impact.OtherObjectives = append(impact.OtherObjectives, r.Key())
			impact.CrossCheck = append(impact.CrossCheck, fmt.Sprintf(
				"同一活动的其他引用 %s 不在本次修改范围内，其匹配状态与评估证据需一并复核。", r.Key()))
		}
		if len(impact.OtherObjectives) == 0 {
			impact.CrossCheck = append(impact.CrossCheck, "该活动仅引用一个目标；修改后仍需复核其评估证据是否支持新版本目标。")
		}
	}
	if impact.HasEvidence {
		impact.CrossCheck = append(impact.CrossCheck, fmt.Sprintf(
			"活动 %s 关联评估 %s（%d 份）、共 %d 条证据；这些证据对所有逐项匹配的共同目标同时有效，版本不匹配的引用不得享用该证据。",
			activity.ID, strings.Join(impact.AssessmentIDs, ", "), len(impact.AssessmentIDs), impact.EvidenceCount))
	} else {
		impact.CrossCheck = append(impact.CrossCheck, fmt.Sprintf(
			"活动 %s 没有任何评估证据；即使标识修正为逐项匹配，覆盖仍不可自动通过。", activity.ID))
	}
	sort.SliceStable(impact.RefImpacts, func(i, j int) bool {
		return impact.RefImpacts[i].Ref.String() < impact.RefImpacts[j].Ref.String()
	})
	sort.SliceStable(impact.OtherObjectives, func(i, j int) bool {
		return impact.OtherObjectives[i].String() < impact.OtherObjectives[j].String()
	})
	return impact, nil
}

func changeMatchesRef(c RefChange, r ObjectiveRef) bool {
	if !c.From.IsZero() {
		return r.Key().Equal(c.From)
	}
	return r.ObjectiveID == c.To.ID
}

func previewChange(ds *Dataset, r ObjectiveRef, c RefChange) *ChangePreview {
	p := &ChangePreview{From: r.Key(), To: c.To, BeforeState: refState(ds, r)}
	target := ObjectiveRef{ObjectiveID: c.To.ID, Version: c.To.Version}
	p.AfterState = refState(ds, target)
	switch p.AfterState {
	case "exact":
		p.Fixed = true
		p.Note = "修改后与当前目标标识@版本逐项匹配；若活动证据齐全，该目标覆盖成立。"
	case "version-mismatch":
		p.Breaks = true
		p.Note = "目标标识存在但版本仍不一致，修改未消除冲突。"
	case "unknown-objective":
		p.Breaks = true
		p.Note = "目标标识在当前注册表中不存在，修改后成为多余引用。"
	}
	return p
}

func refState(ds *Dataset, r ObjectiveRef) string {
	obj, ok := ds.ObjectiveByID(r.ObjectiveID)
	if !ok {
		return "unknown-objective"
	}
	if r.Key().Equal(obj.Key()) {
		return "exact"
	}
	return "version-mismatch"
}

// CompareRow contrasts the legacy id-only matrix with the strict matrix.
type CompareRow struct {
	Objective        Key      `json:"objective"`
	Title            string   `json:"title"`
	NaiveRawStatus   string   `json:"naive_raw_status"`
	StrictRawStatus  string   `json:"strict_raw_status"`
	Diverges         bool     `json:"diverges"`
	FalseComplete    bool     `json:"false_complete"`
	NaiveActivities  []string `json:"naive_activities"`
	StrictActivities []string `json:"strict_activities"`
	Explanation      string   `json:"explanation"`
}

// Compare runs both matchers and pinpoints the false-complete rows.
func Compare(ds *Dataset, now time.Time) *CompareReport {
	naive := BuildReport(ds, now, ModeIDOnly)
	strict := BuildReport(ds, now, ModeStrict)
	cr := &CompareReport{
		GeneratedAt: now.UTC().Format(time.RFC3339),
		Naive:       naive,
		Strict:      strict,
		Rows:        []CompareRow{},
	}
	naiveByKey := map[string]ObjectiveCoverage{}
	for _, row := range naive.Objectives {
		naiveByKey[row.Objective.String()] = row
	}
	for _, srow := range strict.Objectives {
		nrow := naiveByKey[srow.Objective.String()]
		row := CompareRow{
			Objective:        srow.Objective,
			Title:            srow.Title,
			NaiveRawStatus:   nrow.RawStatus,
			StrictRawStatus:  srow.RawStatus,
			NaiveActivities:  activityIDs(nrow.ExactActivities),
			StrictActivities: activityIDs(srow.ExactActivities),
		}
		row.Diverges = row.NaiveRawStatus != row.StrictRawStatus
		row.FalseComplete = row.NaiveRawStatus == StatusCovered && srow.RawStatus != StatusCovered
		switch {
		case row.FalseComplete:
			row.Explanation = "旧的按 ID 匹配把旧版本引用（及其证据）计入覆盖；逐项匹配后真实状态为 " + srow.RawStatus + "。"
		case row.Diverges:
			row.Explanation = "两种匹配规则结论不同：id-only=" + nrow.RawStatus + "，strict=" + srow.RawStatus + "。"
		default:
			row.Explanation = "两种规则结论一致。"
		}
		if row.FalseComplete {
			cr.FalseCompleteCount++
		}
		cr.Rows = append(cr.Rows, row)
	}
	return cr
}

// CompareReport is the side-by-side matcher comparison.
type CompareReport struct {
	GeneratedAt        string       `json:"generated_at"`
	Naive              *Report      `json:"naive_id_only"`
	Strict             *Report      `json:"strict"`
	Rows               []CompareRow `json:"rows"`
	FalseCompleteCount int          `json:"false_complete_objectives"`
}

func activityIDs(acs []ActivityCover) []string {
	ids := make([]string, 0, len(acs))
	for _, ac := range acs {
		ids = append(ids, ac.ActivityID)
	}
	sort.Strings(ids)
	return ids
}
