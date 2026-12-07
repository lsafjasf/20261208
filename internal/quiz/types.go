package quiz

// Question type identifiers.
const (
	TypeSingleChoice = "single_choice"
	TypeMultiple     = "multiple_choice"
	TypeFillBlank    = "fill_blank"
	TypeImage        = "image"
)

// RunSettings describes how a quiz run is presented to the learner.
// Legacy quizzes keep exactly the settings they were created with.
type RunSettings struct {
	TimeLimitSeconds int    `json:"timeLimitSeconds"`
	Hint             string `json:"hint"`
	Shuffle          bool   `json:"shuffle"`
	MaxAttempts      int    `json:"maxAttempts"`
	Interaction      string `json:"interaction"`
}

// Option is one selectable answer option.
type Option struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Correct bool   `json:"correct"`
}

// Question is a single quiz item.
type Question struct {
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	Stem        string   `json:"stem"`
	Instruction string   `json:"instruction"`
	Alternative string   `json:"alternativeInteraction"`
	ImageURL    string   `json:"imageUrl,omitempty"`
	ImageAlt    string   `json:"imageAlt,omitempty"`
	Options     []Option `json:"options,omitempty"`
	// Answer holds the correct option IDs for choice questions or the
	// accepted text answers for fill-blank questions.
	Answer           []string `json:"answer"`
	TimeLimitSeconds int      `json:"timeLimitSeconds,omitempty"`
	Hint             string   `json:"hint,omitempty"`
}

// Quiz is a versioned question paper.
type Quiz struct {
	ID          string      `json:"id"`
	Version     int         `json:"version"`
	Legacy      bool        `json:"legacy"`
	RunSettings RunSettings `json:"runSettings"`
	Questions   []Question  `json:"questions"`
}

// Issue severity levels.
const (
	SeverityBlocker  = "blocker"
	SeverityCritical = "critical"
	SeverityInfo     = "info"
)

// Issue is a single validation finding.
type Issue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	QuizID   string `json:"quizId"`
	Question string `json:"questionId,omitempty"`
	Message  string `json:"message"`
}

// Report is the full validation outcome for one quiz.
type Report struct {
	QuizID               string  `json:"quizId"`
	Version              int     `json:"version"`
	Legacy               bool    `json:"legacy"`
	ConsistencyOK        bool    `json:"consistencyOk"`
	MouseCompletable     bool    `json:"mouseCompletable"`
	KeyboardCompletable  bool    `json:"keyboardCompletable"`
	ScreenReaderComplete bool    `json:"screenReaderAnnouncesEverything"`
	Issues               []Issue `json:"issues"`
}
