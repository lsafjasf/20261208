package hwdiag

type Assignment struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Subject string `json:"subject"`
	Date    string `json:"date"`
}

type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Student struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	GroupID string `json:"groupId"`
}

type Pattern struct {
	Match       string `json:"match"`
	MatchKind   string `json:"matchKind"`
	Cause       string `json:"cause"`
	Concept     string `json:"concept"`
	Signal      string `json:"signal"`
	Description string `json:"description"`
}

type QuestionVersion struct {
	Version        string    `json:"version"`
	Stem           string    `json:"stem"`
	AnswerFormat   string    `json:"answerFormat"`
	Concept        string    `json:"concept"`
	CorrectAnswers []string  `json:"correctAnswers"`
	Patterns       []Pattern `json:"patterns"`
	Note           string    `json:"note,omitempty"`
}

type Question struct {
	ID       string            `json:"id"`
	Title    string            `json:"title"`
	Subject  string            `json:"subject"`
	Versions []QuestionVersion `json:"versions"`
}

type Submission struct {
	ID          string `json:"id"`
	StudentID   string `json:"studentId"`
	GroupID     string `json:"groupId"`
	QuestionID  string `json:"questionId"`
	Version     string `json:"version"`
	Attempt     int    `json:"attempt"`
	Answer      string `json:"answer"`
	Normalized  string `json:"normalized"`
	SubmittedAt string `json:"submittedAt"`
}

type RubricStep struct {
	Step    string `json:"step"`
	Awarded int    `json:"awarded"`
	Max     int    `json:"max"`
	Note    string `json:"note"`
}

type GradingEvidence struct {
	ID              string       `json:"id"`
	SubmissionID    string       `json:"submissionId"`
	QuestionID      string       `json:"questionId"`
	QuestionVersion string       `json:"questionVersion"`
	Grader          string       `json:"grader"`
	Correct         bool         `json:"correct"`
	Score           int          `json:"score"`
	MaxScore        int          `json:"maxScore"`
	MatchedKey      string       `json:"matchedKey,omitempty"`
	Steps           []RubricStep `json:"steps,omitempty"`
	Feedback        string       `json:"feedback,omitempty"`
	GradedAt        string       `json:"gradedAt"`
}

type TeacherCause struct {
	ID              string `json:"id"`
	TargetType      string `json:"targetType"`
	TargetID        string `json:"targetId"`
	QuestionID      string `json:"questionId"`
	QuestionVersion string `json:"questionVersion"`
	Cause           string `json:"cause"`
	Concept         string `json:"concept,omitempty"`
	Teacher         string `json:"teacher"`
	Note            string `json:"note"`
	ConfirmedAt     string `json:"confirmedAt"`
	Priority        string `json:"priority"`
}

type QuestionRevision struct {
	ID                string   `json:"id"`
	QuestionID        string   `json:"questionId"`
	FromVersion       string   `json:"fromVersion"`
	ToVersion         string   `json:"toVersion"`
	Reason            string   `json:"reason"`
	Clarification     string   `json:"clarification"`
	ChangedFields     []string `json:"changedFields"`
	NewCorrectAnswers []string `json:"newCorrectAnswers"`
	CreatedBy         string   `json:"createdBy"`
	TeacherCauseID    string   `json:"teacherCauseId"`
	CreatedAt         string   `json:"createdAt"`
}
