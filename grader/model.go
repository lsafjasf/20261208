package grader

import "time"

const (
	ScopeClass  = "class"
	ScopeHidden = "hidden"
)

type Dimension struct {
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	MaxScore     float64  `json:"max_score"`
	Weight       float64  `json:"weight"`
	MinCoverage  float64  `json:"min_coverage"`
	Required     bool     `json:"required"`
	EvidenceKeys []string `json:"evidence_keys"`
}

type Rubric struct {
	ID                   string      `json:"id"`
	Label                string      `json:"label"`
	Dimensions           []Dimension `json:"dimensions"`
	PassScore            float64     `json:"pass_score"`
	HiddenScoreTolerance float64     `json:"hidden_score_tolerance"`
}

type Evidence struct {
	DimensionID string  `json:"dimension_id"`
	Coverage    float64 `json:"coverage"`
	Quote       string  `json:"quote"`
}

type Answer struct {
	ID       string     `json:"id"`
	Student  string     `json:"student"`
	Scope    string     `json:"scope"`
	Quality  string     `json:"quality"`
	Evidence []Evidence `json:"evidence"`
}

type ManualGrade struct {
	Score      float64   `json:"score"`
	Reason     string    `json:"reason"`
	Teacher    string    `json:"teacher"`
	RecordedAt time.Time `json:"recorded_at"`
}

type TeacherAdjustment struct {
	AnswerID string      `json:"answer_id"`
	Manual   ManualGrade `json:"manual"`
}

type Result struct {
	AnswerID        string       `json:"answer_id"`
	AutoScore       float64      `json:"auto_score"`
	FinalScore      float64      `json:"final_score"`
	Manual          *ManualGrade `json:"manual,omitempty"`
	Confirmed       bool         `json:"confirmed"`
	RubricVersionID string       `json:"rubric_version_id"`
	UpdatedAt       time.Time    `json:"updated_at"`
}

func (r Result) ManualLocked() bool {
	return r.Manual != nil || r.Confirmed
}

func (r Result) Final() float64 {
	if r.Manual != nil {
		return r.Manual.Score
	}
	return r.AutoScore
}

type HiddenSample struct {
	Answer        Answer           `json:"answer"`
	ExpectedMin   float64          `json:"expected_min"`
	ExpectedMax   float64          `json:"expected_max"`
	ExpectedPass  bool             `json:"expected_pass"`
	BaselineGrade *GradeAssessment `json:"baseline_grade,omitempty"`
}

type VersionBundle struct {
	ID                 string              `json:"id"`
	ParentID           string              `json:"parent_id,omitempty"`
	CreatedAt          time.Time           `json:"created_at"`
	Author             string              `json:"author"`
	Note               string              `json:"note"`
	Rubric             Rubric              `json:"rubric"`
	TeacherAdjustments []TeacherAdjustment `json:"teacher_adjustments"`
	HiddenSamples      []HiddenSample      `json:"hidden_samples"`
}

type Scenario struct {
	CurrentVersion  VersionBundle
	ProposedVersion VersionBundle
	ClassAnswers    []Answer
	InitialResults  map[string]Result
	StoreRoot       string
}
