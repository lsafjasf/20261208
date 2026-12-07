// Package coursecover implements a strict coverage-matrix checker for
// course objectives. Objectives are identified by the composite key
// objective_id@version: after a curriculum revision an activity that still
// references an old identifier/version must never count as coverage.
//
// The tool uses only the Go 1.24 standard library.
package coursecover

import (
	"sort"
	"strings"
)

// Key is the item-by-item match key "OBJECTIVE-ID@VERSION".
type Key struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

// ParseKey parses "OBJ-01@v2". Empty version is tolerated but the
// canonical matching always compares both fields exactly.
func ParseKey(s string) Key {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '@'); i >= 0 {
		return Key{ID: strings.TrimSpace(s[:i]), Version: strings.TrimSpace(s[i+1:])}
	}
	return Key{ID: s}
}

func (k Key) String() string {
	if k.Version == "" {
		return k.ID
	}
	return k.ID + "@" + k.Version
}

func (k Key) Equal(other Key) bool { return k.ID == other.ID && k.Version == other.Version }

// IsZero reports whether the key is empty.
func (k Key) IsZero() bool { return k.ID == "" && k.Version == "" }

// Objective is a current course-goal row in the revised registry.
type Objective struct {
	ID        string `json:"id"`
	Version   string `json:"version"`
	Title     string `json:"title"`
	Statement string `json:"statement,omitempty"`
	RevisedAt string `json:"revised_at,omitempty"`
}

// Key returns the current composite key of the objective.
func (o Objective) Key() Key { return Key{ID: o.ID, Version: o.Version} }

// ObjectiveRef is the identifier/version snapshot an activity carries.
// It records which objective version the activity was designed against.
type ObjectiveRef struct {
	ObjectiveID string `json:"objective_id"`
	Version     string `json:"version"`
}

func (r ObjectiveRef) Key() Key { return Key{ID: r.ObjectiveID, Version: r.Version} }

// Activity is a teaching activity that may be jointly referenced by
// several objectives.
type Activity struct {
	ID            string         `json:"id"`
	Version       string         `json:"version"`
	Title         string         `json:"title"`
	Status        string         `json:"status,omitempty"` // active (default) | retired
	Owner         string         `json:"owner,omitempty"`
	ObjectiveRefs []ObjectiveRef `json:"objective_refs"`
}

// IsRetired reports whether the activity has been formally retired.
func (a Activity) IsRetired() bool { return strings.EqualFold(strings.TrimSpace(a.Status), "retired") }

// Evidence is one piece of assessment evidence (artifact, score sheet,
// repository link, ...). A coverage claim without any evidence is never
// auto-passed.
type Evidence struct {
	Kind     string `json:"kind"`
	Location string `json:"location"`
	Note     string `json:"note,omitempty"`
}

// Assessment is linked to exactly one activity and carries the evidence
// produced by evaluating it.
type Assessment struct {
	ID         string     `json:"id"`
	ActivityID string     `json:"activity_id"`
	Title      string     `json:"title"`
	Status     string     `json:"status"` // recorded | graded | pending
	GradedAt   string     `json:"graded_at,omitempty"`
	Evidence   []Evidence `json:"evidence"`
}

// HasEvidence reports whether the assessment carries at least one
// non-empty evidence item.
func (a Assessment) HasEvidence() bool {
	for _, e := range a.Evidence {
		if strings.TrimSpace(e.Location) != "" || strings.TrimSpace(e.Kind) != "" {
			return true
		}
	}
	return false
}

// Exemption is a teacher-marked waiver. It overlays a coverage gap for
// the gate but never removes the raw gap from the report.
type Exemption struct {
	ID               string `json:"id"`
	ObjectiveID      string `json:"objective_id"`
	ObjectiveVersion string `json:"objective_version,omitempty"`
	IssueKind        string `json:"issue_kind,omitempty"` // "" | no-exact-activity | evidence-required | version-mismatch
	Teacher          string `json:"teacher"`
	Reason           string `json:"reason"`
	BasisRef         string `json:"basis_ref,omitempty"`
	CreatedAt        string `json:"created_at"`
	ExpiresAt        string `json:"expires_at,omitempty"`
}

// RevisionChange records one traceable curriculum revision action.
type RevisionChange struct {
	Kind        string `json:"kind"` // version-bump | renumber-merge | retarget | retire | candidate-adoption | exemption
	ObjectiveID string `json:"objective_id,omitempty"`
	ActivityID  string `json:"activity_id,omitempty"`
	CandidateID string `json:"candidate_id,omitempty"`
	From        string `json:"from,omitempty"`
	To          string `json:"to,omitempty"`
}

// RevisionBasis is the course-revision rationale stored as JSON.
type RevisionBasis struct {
	ID      string           `json:"id"`
	Date    string           `json:"date"`
	Type    string           `json:"type"`
	Teacher string           `json:"teacher,omitempty"`
	Summary string           `json:"summary"`
	Basis   string           `json:"basis"`
	Changes []RevisionChange `json:"changes,omitempty"`
}

// Candidate is a locally mocked activity candidate produced for a gap.
type Candidate struct {
	ID                string     `json:"id"`
	ObjectiveID       string     `json:"objective_id"`
	ObjectiveVersion  string     `json:"objective_version"`
	Title             string     `json:"title"`
	ActivityVersion   string     `json:"activity_version"`
	Summary           string     `json:"summary"`
	Template          string     `json:"template,omitempty"`
	SuggestedEvidence []Evidence `json:"suggested_evidence"`
	Source            string     `json:"source"`
}

// CandidateKey returns the strict objective key the candidate targets.
func (c Candidate) ObjectiveKey() Key { return Key{ID: c.ObjectiveID, Version: c.ObjectiveVersion} }

// Dataset is the in-memory view of all JSON source files.
type Dataset struct {
	CourseID    string
	CourseTitle string
	Objectives  []Objective
	Activities  []Activity
	Assessments []Assessment
	Exemptions  []Exemption
	Revisions   []RevisionBasis
	Candidates  []Candidate
}

// ObjectiveByID returns the current objective with the given id.
func (d *Dataset) ObjectiveByID(id string) (Objective, bool) {
	for _, o := range d.Objectives {
		if o.ID == id {
			return o, true
		}
	}
	return Objective{}, false
}

// ActivityByID returns the activity with the given id.
func (d *Dataset) ActivityByID(id string) (Activity, bool) {
	for _, a := range d.Activities {
		if a.ID == id {
			return a, true
		}
	}
	return Activity{}, false
}

// AssessmentsForActivity returns all assessments linked to an activity.
func (d *Dataset) AssessmentsForActivity(activityID string) []Assessment {
	var out []Assessment
	for _, a := range d.Assessments {
		if a.ActivityID == activityID {
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// EvidenceCountForActivity totals evidence items across the activity's
// assessments.
func (d *Dataset) EvidenceCountForActivity(activityID string) int {
	n := 0
	for _, a := range d.AssessmentsForActivity(activityID) {
		n += len(a.Evidence)
	}
	return n
}

// HasActivityEvidence reports whether the activity has any assessment
// carrying evidence.
func (d *Dataset) HasActivityEvidence(activityID string) bool {
	for _, a := range d.AssessmentsForActivity(activityID) {
		if a.HasEvidence() {
			return true
		}
	}
	return false
}

// ActiveActivities returns non-retired activities in stable id order.
func (d *Dataset) ActiveActivities() []Activity {
	var out []Activity
	for _, a := range d.Activities {
		if !a.IsRetired() {
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
