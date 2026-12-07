package domain

import "time"

const SchemaVersion = 1

type MemberStatus string

const (
	MemberActive MemberStatus = "active"
	MemberLeft   MemberStatus = "left"
)

type TaskStatus string

const (
	TaskOpen              TaskStatus = "open"
	TaskInProgress        TaskStatus = "in_progress"
	TaskCompleted         TaskStatus = "completed"
	TaskNeedsReassignment TaskStatus = "needs_reassignment"
)

type ActivityKind string

const (
	ActivityCommit  ActivityKind = "commit"
	ActivityComment ActivityKind = "comment"
	ActivityMeeting ActivityKind = "meeting"
)

type OutputKind string

const (
	OutputCode     OutputKind = "code"
	OutputTest     OutputKind = "test"
	OutputDesign   OutputKind = "design"
	OutputDocument OutputKind = "document"
	OutputData     OutputKind = "data"
	OutputReview   OutputKind = "review"
)

type EvidenceStatus string

const (
	EvidenceProposed EvidenceStatus = "proposed"
	EvidenceVerified EvidenceStatus = "verified"
	EvidenceRejected EvidenceStatus = "rejected"
)

type AppealStatus string

const (
	AppealOpen     AppealStatus = "open"
	AppealAccepted AppealStatus = "accepted"
	AppealPartial  AppealStatus = "partially_accepted"
	AppealRejected AppealStatus = "rejected"
)

type Member struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Status   MemberStatus `json:"status"`
	JoinedAt time.Time    `json:"joined_at"`
	LeftAt   *time.Time   `json:"left_at,omitempty"`
}

type Task struct {
	ID             string     `json:"id"`
	Title          string     `json:"title"`
	Description    string     `json:"description,omitempty"`
	AssigneeID     string     `json:"assignee_id"`
	ParticipantIDs []string   `json:"participant_ids,omitempty"`
	Status         TaskStatus `json:"status"`
	CreatedAt      time.Time  `json:"created_at"`
}

type Activity struct {
	ID          string       `json:"id"`
	MemberID    string       `json:"member_id"`
	TaskID      string       `json:"task_id"`
	Kind        ActivityKind `json:"kind"`
	OccurredAt  time.Time    `json:"occurred_at"`
	Summary     string       `json:"summary,omitempty"`
	Source      string       `json:"source"`
	Anonymous   bool         `json:"anonymous"`
	AnonymousAs string       `json:"anonymous_as,omitempty"`
}

type OutputEvidence struct {
	ID          string         `json:"id"`
	MemberID    string         `json:"member_id"`
	TaskID      string         `json:"task_id"`
	Kind        OutputKind     `json:"kind"`
	Title       string         `json:"title"`
	Locator     string         `json:"locator"`
	Description string         `json:"description,omitempty"`
	Impact      int            `json:"impact"`
	Status      EvidenceStatus `json:"status"`
	Origin      string         `json:"origin"`
	AppealID    string         `json:"appeal_id,omitempty"`
	MaterialID  string         `json:"material_id,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
	ReviewedAt  *time.Time     `json:"reviewed_at,omitempty"`
}

type AppealMaterial struct {
	ID               string         `json:"id"`
	TaskID           string         `json:"task_id"`
	Kind             OutputKind     `json:"kind"`
	Title            string         `json:"title"`
	Locator          string         `json:"locator"`
	Description      string         `json:"description,omitempty"`
	Impact           int            `json:"impact"`
	Status           EvidenceStatus `json:"status"`
	OutputEvidenceID string         `json:"output_evidence_id"`
	SubmittedAt      time.Time      `json:"submitted_at"`
}

type Appeal struct {
	ID                 string           `json:"id"`
	MemberID           string           `json:"member_id"`
	Statement          string           `json:"statement"`
	Status             AppealStatus     `json:"status"`
	TaskIDs            []string         `json:"task_ids"`
	Materials          []AppealMaterial `json:"materials"`
	CreatedAt          time.Time        `json:"created_at"`
	UpdatedAt          time.Time        `json:"updated_at"`
	LastAdjudicationID string           `json:"last_adjudication_id,omitempty"`
}

type Ruling struct {
	MaterialID string         `json:"material_id"`
	TaskID     string         `json:"task_id"`
	EvidenceID string         `json:"evidence_id"`
	Outcome    EvidenceStatus `json:"outcome"`
	Impact     int            `json:"impact"`
	Reason     string         `json:"reason"`
}

type Adjudication struct {
	ID                string               `json:"id"`
	AppealID          string               `json:"appeal_id"`
	Reviewer          string               `json:"reviewer"`
	Decision          AppealStatus         `json:"decision"`
	Notes             string               `json:"notes"`
	Rulings           []Ruling             `json:"rulings"`
	OriginalGraphs    map[string]TaskGraph `json:"original_graphs"`
	RecalculatedTasks []string             `json:"recalculated_tasks"`
	DecidedAt         time.Time            `json:"decided_at"`
}
