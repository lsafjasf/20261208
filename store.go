package coursecover

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
)

// Store is a JSON-file-backed repository. Teacher exemptions and
// curriculum-revision basis live in their own JSON files and are
// appended, never silently merged into the objective/activity records.
type Store struct {
	Dir         string
	CourseID    string
	CourseTitle string
	Objectives  []Objective
	Activities  []Activity
	Assessments []Assessment
	Exemptions  []Exemption
	Revisions   []RevisionBasis
	Candidates  []Candidate
}

// Open loads every JSON document under dir. Missing optional files are
// treated as empty; malformed JSON is an error.
func Open(dir string) (*Store, error) {
	s := &Store{Dir: dir}
	if err := s.loadObjectives(); err != nil {
		return nil, err
	}
	var activitiesDoc struct {
		Activities []Activity `json:"activities"`
	}
	if err := s.loadNamed("activities.json", &activitiesDoc); err != nil {
		return nil, err
	}
	s.Activities = activitiesDoc.Activities
	var assessmentsDoc struct {
		Assessments []Assessment `json:"assessments"`
	}
	if err := s.loadNamed("assessments.json", &assessmentsDoc); err != nil {
		return nil, err
	}
	s.Assessments = assessmentsDoc.Assessments
	var exemptionsDoc struct {
		Exemptions []Exemption `json:"exemptions"`
	}
	if err := s.loadNamed("exemptions.json", &exemptionsDoc); err != nil {
		return nil, err
	}
	s.Exemptions = exemptionsDoc.Exemptions
	var revisionsDoc struct {
		Revisions []RevisionBasis `json:"revisions"`
	}
	if err := s.loadNamed("revisions.json", &revisionsDoc); err != nil {
		return nil, err
	}
	s.Revisions = revisionsDoc.Revisions
	var candidatesDoc struct {
		Candidates []Candidate `json:"candidates"`
	}
	if err := s.loadNamed("activity-candidates.json", &candidatesDoc); err != nil {
		return nil, err
	}
	s.Candidates = candidatesDoc.Candidates
	return s, nil
}

func (s *Store) loadObjectives() error {
	var doc struct {
		CourseID    string      `json:"course_id"`
		CourseTitle string      `json:"course_title"`
		Objectives  []Objective `json:"objectives"`
	}
	if err := s.loadNamed("objectives.json", &doc); err != nil {
		return err
	}
	s.CourseID = doc.CourseID
	s.CourseTitle = doc.CourseTitle
	s.Objectives = doc.Objectives
	return nil
}

func (s *Store) loadNamed(name string, dst any) error {
	data, err := os.ReadFile(filepath.Join(s.Dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("解析 %s 失败: %w", name, err)
	}
	return nil
}

// Dataset projects the store into the read-only engine input.
func (s *Store) Dataset() *Dataset {
	return &Dataset{
		CourseID:    s.CourseID,
		CourseTitle: s.CourseTitle,
		Objectives:  s.Objectives,
		Activities:  s.Activities,
		Assessments: s.Assessments,
		Exemptions:  s.Exemptions,
		Revisions:   s.Revisions,
		Candidates:  s.Candidates,
	}
}

// WriteJSONFile marshals v as indented JSON, creating parent dirs.
func WriteJSONFile(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func (s *Store) writeNamed(name string, v any) error {
	return WriteJSONFile(filepath.Join(s.Dir, name), v)
}

// SaveActivities persists the current activity list.
func (s *Store) SaveActivities() error {
	return s.writeNamed("activities.json", struct {
		Activities []Activity `json:"activities"`
	}{s.Activities})
}

// SaveExemptions persists exemption records.
func (s *Store) SaveExemptions() error {
	return s.writeNamed("exemptions.json", struct {
		Exemptions []Exemption `json:"exemptions"`
	}{s.Exemptions})
}

// SaveRevisions persists revision-basis records.
func (s *Store) SaveRevisions() error {
	return s.writeNamed("revisions.json", struct {
		Revisions []RevisionBasis `json:"revisions"`
	}{s.Revisions})
}

// SaveCandidates persists the mock candidate file.
func (s *Store) SaveCandidates(generatedAt string) error {
	return s.writeNamed("activity-candidates.json", struct {
		GeneratedBy string      `json:"generated_by"`
		GeneratedAt string      `json:"generated_at"`
		Candidates  []Candidate `json:"candidates"`
	}{GeneratedBy: "coursecover mock (local, deterministic)", GeneratedAt: generatedAt, Candidates: s.Candidates})
}

// AddExemption appends a teacher exemption and persists it.
func (s *Store) AddExemption(e Exemption) error {
	if e.ID == "" {
		e.ID = s.NextExemptionID()
	}
	for _, ex := range s.Exemptions {
		if ex.ID == e.ID {
			return fmt.Errorf("豁免编号 %s 已存在", e.ID)
		}
	}
	s.Exemptions = append(s.Exemptions, e)
	return s.SaveExemptions()
}

// AddRevision appends a curriculum-revision basis record.
func (s *Store) AddRevision(r RevisionBasis) error {
	if r.ID == "" {
		r.ID = s.NextRevisionID()
	}
	for _, rev := range s.Revisions {
		if rev.ID == r.ID {
			return fmt.Errorf("修订依据编号 %s 已存在", r.ID)
		}
	}
	s.Revisions = append(s.Revisions, r)
	return s.SaveRevisions()
}

var numericSuffix = regexp.MustCompile(`-(\d+)$`)

func maxNumericSuffix(ids []string, prefix string) int {
	max := 0
	for _, id := range ids {
		if m := numericSuffix.FindStringSubmatch(id); len(m) == 2 {
			if n, err := strconv.Atoi(m[1]); err == nil && stringsHasPrefix(id, prefix) {
				if n > max {
					max = n
				}
			}
		}
	}
	return max
}

func stringsHasPrefix(s, p string) bool { return len(s) >= len(p) && s[:len(p)] == p }

// NextExemptionID returns the next EXM-NNN id.
func (s *Store) NextExemptionID() string {
	ids := make([]string, 0, len(s.Exemptions))
	for _, e := range s.Exemptions {
		ids = append(ids, e.ID)
	}
	return fmt.Sprintf("EXM-%03d", maxNumericSuffix(ids, "EXM-")+1)
}

// NextRevisionID returns the next REV-NNN id (legacy dated ids are ignored).
func (s *Store) NextRevisionID() string {
	ids := make([]string, 0, len(s.Revisions))
	for _, r := range s.Revisions {
		ids = append(ids, r.ID)
	}
	return fmt.Sprintf("REV-%03d", maxNumericSuffix(ids, "REV-")+1)
}

// NextActivityID returns the next ACT-NN id.
func (s *Store) NextActivityID() string {
	ids := make([]string, 0, len(s.Activities))
	for _, a := range s.Activities {
		ids = append(ids, a.ID)
	}
	return fmt.Sprintf("ACT-%02d", maxNumericSuffix(ids, "ACT-")+1)
}

// RetargetRef changes one objective reference of an activity and saves
// the activity file. The caller records the RevisionBasis separately.
func (s *Store) RetargetRef(activityID string, from, to Key) (*Activity, error) {
	for i := range s.Activities {
		a := &s.Activities[i]
		if a.ID != activityID {
			continue
		}
		for j := range a.ObjectiveRefs {
			r := &a.ObjectiveRefs[j]
			if r.Key().Equal(from) {
				for _, other := range a.ObjectiveRefs {
					if other.Key().Equal(to) {
						return nil, fmt.Errorf("活动 %s 已存在引用 %s，不能重复改指", activityID, to.String())
					}
				}
				r.ObjectiveID = to.ID
				r.Version = to.Version
				if err := s.SaveActivities(); err != nil {
					return nil, err
				}
				cp := *a
				return &cp, nil
			}
		}
		return nil, fmt.Errorf("活动 %s 上找不到引用 %s", activityID, from.String())
	}
	return nil, fmt.Errorf("活动 %q 不存在", activityID)
}

// Retire marks an activity retired and saves the activity file.
func (s *Store) Retire(activityID string) (*Activity, error) {
	for i := range s.Activities {
		a := &s.Activities[i]
		if a.ID != activityID {
			continue
		}
		a.Status = "retired"
		if err := s.SaveActivities(); err != nil {
			return nil, err
		}
		cp := *a
		return &cp, nil
	}
	return nil, fmt.Errorf("活动 %q 不存在", activityID)
}

// AdoptCandidate appends a mocked candidate as a real active activity
// aligned to the candidate's current objective key.
func (s *Store) AdoptCandidate(c Candidate) (Activity, error) {
	a := Activity{
		ID:      s.NextActivityID(),
		Version: firstNonEmpty(c.ActivityVersion, "v1"),
		Title:   c.Title,
		Status:  "active",
		Owner:   "mock-adoption",
		ObjectiveRefs: []ObjectiveRef{{
			ObjectiveID: c.ObjectiveID,
			Version:     c.ObjectiveVersion,
		}},
	}
	s.Activities = append(s.Activities, a)
	if err := s.SaveActivities(); err != nil {
		return Activity{}, err
	}
	return a, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// SortedActivities is a convenience for deterministic output.
func SortedActivities(activities []Activity) []Activity {
	out := append([]Activity(nil), activities...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
