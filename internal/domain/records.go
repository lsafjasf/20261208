package domain

import "time"

// MeetingVersion 是会议的一次不可变快照，单独存放于 meetings.json。
type MeetingVersion struct {
	ID              string    `json:"id"`
	MeetingID       string    `json:"meetingId"`
	Version         int       `json:"version"`
	Title           string    `json:"title"`
	HeldAt          time.Time `json:"heldAt"`
	TopicIDs        []string  `json:"topicIds"`
	TopicVersionIDs []string  `json:"topicVersionIds"`
	Change          string    `json:"change"`
	CreatedAt       time.Time `json:"createdAt"`
}

const (
	DisputeOpen     = "open"
	DisputeResolved = "resolved"
)

// Dispute 单独存放于 disputes.json，锁定结论不会关闭未决争议。
type Dispute struct {
	ID                      string     `json:"id"`
	TopicID                 string     `json:"topicId"`
	TopicVersionID          string     `json:"topicVersionId"`
	MeetingID               string     `json:"meetingId"`
	Question                string     `json:"question"`
	SupportDiscussionIDs    []string   `json:"supportDiscussionIds"`
	OppositionDiscussionIDs []string   `json:"oppositionDiscussionIds"`
	Status                  string     `json:"status"`
	Resolution              string     `json:"resolution,omitempty"`
	OpenedAt                time.Time  `json:"openedAt"`
	ClosedAt                *time.Time `json:"closedAt,omitempty"`
}

const (
	ProposalOpen      = "proposed"
	ProposalWithdrawn = "withdrawn"
)

// Proposal 是行动上游的正式提案；撤回后状态与原因永久留痕。
type Proposal struct {
	ID             string    `json:"id"`
	TopicID        string    `json:"topicId"`
	TopicVersionID string    `json:"topicVersionId"`
	MeetingID      string    `json:"meetingId"`
	Participant    string    `json:"participant"`
	Text           string    `json:"text"`
	Status         string    `json:"status"`
	WithdrawnBy    string    `json:"withdrawnBy,omitempty"`
	WithdrawReason string    `json:"withdrawReason,omitempty"`
	WithdrawnAt    time.Time `json:"withdrawnAt,omitempty"`
}

const (
	TaskPlanned        = "planned"
	TaskInProgress     = "in_progress"
	TaskCompleted      = "completed"
	TaskBlocked        = "blocked"
	TaskReviewRequired = "review_required"
	TaskStaleCompleted = "stale_completed"
)

// Task 属于某提案，并可依赖其他任务。Downstream 由依赖图反向计算。
type Task struct {
	ID               string   `json:"id"`
	ProposalID       string   `json:"proposalId"`
	Title            string   `json:"title"`
	Owner            string   `json:"owner"`
	Status           string   `json:"status"`
	DependsOnTaskIDs []string `json:"dependsOnTaskIds,omitempty"`
}

const (
	ActionProposalWithdrawn = "proposal_withdrawn"
	ActionDownstreamCheck   = "downstream_dependency_check"
)

// ActionChange 是任务状态的一次变化，单独存放于 action-changes.json。
type ActionChange struct {
	ID         string    `json:"id"`
	ProposalID string    `json:"proposalId"`
	TaskID     string    `json:"taskId"`
	Kind       string    `json:"kind"`
	FromStatus string    `json:"fromStatus"`
	ToStatus   string    `json:"toStatus"`
	Reason     string    `json:"reason"`
	Downstream bool      `json:"downstream"`
	CreatedAt  time.Time `json:"createdAt"`
}

// WithdrawalResult 是一次撤回检查的即时结果。
type WithdrawalResult struct {
	ProposalID        string         `json:"proposalId"`
	AffectedTaskIDs   []string       `json:"affectedTaskIds"`
	DirectTaskIDs     []string       `json:"directTaskIds"`
	DownstreamTaskIDs []string       `json:"downstreamTaskIds"`
	Changes           []ActionChange `json:"changes"`
	AlreadyWithdrawn  bool           `json:"alreadyWithdrawn"`
}
