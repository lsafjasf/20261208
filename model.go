package decisionchain

// File is the common JSON envelope used by every demo-data file.
type File[T any] struct {
	Schema string `json:"schema"`
	Items  []T    `json:"items"`
}

type Meeting struct {
	ID         string      `json:"id"`
	Title      string      `json:"title"`
	HeldAt     string      `json:"heldAt"`
	Sequence   int         `json:"sequence"`
	Utterances []Utterance `json:"utterances"`
}

type Utterance struct {
	ID        string   `json:"id"`
	MeetingID string   `json:"meetingId"`
	Order     int      `json:"order"`
	Speaker   string   `json:"speaker"`
	Text      string   `json:"text"`
	SpokenAt  string   `json:"spokenAt"`
	Start     string   `json:"start"`
	End       string   `json:"end"`
	OverlapOf []string `json:"overlapOf,omitempty"`
	Tags      []string `json:"tags,omitempty"`
}

type Confirmation struct {
	Confirmer           string   `json:"confirmer"`
	ConfirmedAt         string   `json:"confirmedAt"`
	Note                string   `json:"note"`
	SourceUtteranceIDs  []string `json:"sourceUtteranceIds"`
	ApprovalEvidenceIDs []string `json:"approvalEvidenceIds"`
}

type Candidate struct {
	ID           string        `json:"id"`
	MeetingID    string        `json:"meetingId"`
	Title        string        `json:"title"`
	Summary      string        `json:"summary"`
	SourceIDs    []string      `json:"sourceUtteranceIds"`
	Status       string        `json:"status"`
	CreatedAt    string        `json:"createdAt"`
	CreatedBy    string        `json:"createdBy"`
	Confirmation *Confirmation `json:"confirmation,omitempty"`
	DecisionID   string        `json:"decisionId"`
}

type Decision struct {
	ID           string        `json:"id"`
	Title        string        `json:"title"`
	Text         string        `json:"text"`
	Status       string        `json:"status"`
	MeetingID    string        `json:"meetingId"`
	CandidateID  string        `json:"candidateId"`
	CreatedAt    string        `json:"createdAt"`
	ConfirmedAt  string        `json:"confirmedAt"`
	Confirmation *Confirmation `json:"confirmation,omitempty"`
	RevocationID string        `json:"revocationId,omitempty"`
	RevokedAt    string        `json:"revokedAt,omitempty"`
}

type Evidence struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Source     string `json:"source"`
	Reference  string `json:"reference"`
	Actor      string `json:"actor"`
	CapturedAt string `json:"capturedAt"`
	Detail     string `json:"detail,omitempty"`
}

type ActionHistoryEntry struct {
	At     string `json:"at"`
	From   string `json:"from,omitempty"`
	To     string `json:"to"`
	Reason string `json:"reason"`
	Actor  string `json:"actor,omitempty"`
	RefID  string `json:"refId,omitempty"`
}

type Action struct {
	ID                  string               `json:"id"`
	Title               string               `json:"title"`
	Owner               string               `json:"owner"`
	CreatedAt           string               `json:"createdAt"`
	DueAt               string               `json:"dueAt"`
	DueBasis            string               `json:"dueBasis"`
	DueBasisEvidenceIDs []string             `json:"dueBasisEvidenceIds"`
	Status              string               `json:"status"`
	StaleCompleted      bool                 `json:"staleCompleted,omitempty"`
	SourceUtteranceIDs  []string             `json:"sourceUtteranceIds"`
	History             []ActionHistoryEntry `json:"history"`
}

type Link struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	FromType  string `json:"fromType"`
	FromID    string `json:"fromId"`
	ToType    string `json:"toType"`
	ToID      string `json:"toId"`
	CreatedAt string `json:"createdAt"`
	CreatedBy string `json:"createdBy,omitempty"`
	Note      string `json:"note,omitempty"`
}

type Adjustment struct {
	ID         string `json:"id"`
	At         string `json:"at"`
	Actor      string `json:"actor"`
	EntityType string `json:"entityType"`
	EntityID   string `json:"entityId"`
	Field      string `json:"field"`
	OldValue   string `json:"oldValue"`
	NewValue   string `json:"newValue"`
	Reason     string `json:"reason"`
	Basis      string `json:"basis"`
}

type Revocation struct {
	ID                      string   `json:"id"`
	DecisionID              string   `json:"decisionId"`
	Actor                   string   `json:"actor"`
	Reason                  string   `json:"reason"`
	Basis                   string   `json:"basis"`
	BasisEvidenceIDs        []string `json:"basisEvidenceIds"`
	ReplacedBy              string   `json:"replacedBy"`
	RevokedAt               string   `json:"revokedAt"`
	AffectedDecisionIDs     []string `json:"affectedDecisionIds"`
	BasisLostDecisionIDs    []string `json:"basisLostDecisionIds"`
	StoppedActionIDs        []string `json:"stoppedActionIds"`
	ReviewActionIDs         []string `json:"reviewActionIds"`
	StaleCompletedActionIDs []string `json:"staleCompletedActionIds"`
}

type Change struct {
	ID         string `json:"id"`
	At         string `json:"at"`
	Kind       string `json:"kind"`
	EntityType string `json:"entityType"`
	EntityID   string `json:"entityId"`
	OldValue   string `json:"oldValue,omitempty"`
	NewValue   string `json:"newValue,omitempty"`
	Reason     string `json:"reason"`
	Actor      string `json:"actor,omitempty"`
	TriggerID  string `json:"triggerId,omitempty"`
}

// Dataset contains the connected JSON workbench described by the task.
type Dataset struct {
	Meetings    []Meeting    `json:"meetings"`
	Candidates  []Candidate  `json:"candidates"`
	Decisions   []Decision   `json:"decisions"`
	Evidence    []Evidence   `json:"evidence"`
	Actions     []Action     `json:"actions"`
	Links       []Link       `json:"links"`
	Adjustments []Adjustment `json:"adjustments"`
	Revocations []Revocation `json:"revocations"`
	Changes     []Change     `json:"changes"`
}
