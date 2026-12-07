package model

import "time"

const SchemaVersion = 1

type Outcome string

const (
	OutcomePassed                  Outcome = "passed"
	OutcomeMissing                 Outcome = "missing"
	OutcomeInsufficientExplanation Outcome = "insufficient_explanation"
	OutcomeExpiredEvidence         Outcome = "expired_evidence"
	OutcomeVersionMismatch         Outcome = "version_mismatch"
)

func (o Outcome) IsIssue() bool {
	return o != OutcomePassed
}

func (o Outcome) Valid() bool {
	switch o {
	case OutcomePassed, OutcomeMissing, OutcomeInsufficientExplanation,
		OutcomeExpiredEvidence, OutcomeVersionMismatch:
		return true
	default:
		return false
	}
}

type IssueStatus string

const (
	IssueOpen     IssueStatus = "open"
	IssueReopened IssueStatus = "reopened"
	IssueClosed   IssueStatus = "closed"
)

type BindingStatus string

const (
	BindingMatched         BindingStatus = "matched"
	BindingNoAttachment    BindingStatus = "no_attachment"
	BindingVersionMismatch BindingStatus = "version_mismatch"
	BindingPolicyMismatch  BindingStatus = "policy_version_mismatch"
)

type BindingCheck struct {
	ControlID            string        `json:"controlId"`
	ControlVersion       string        `json:"controlVersion"`
	AttachmentID         string        `json:"attachmentId,omitempty"`
	AttachmentControlVer string        `json:"attachmentControlVersion,omitempty"`
	AttachmentPolicyVer  string        `json:"attachmentPolicyVersion,omitempty"`
	Status               BindingStatus `json:"status"`
	CheckedAt            time.Time     `json:"checkedAt"`
	Reason               string        `json:"reason,omitempty"`
}

type Attachment struct {
	ID               string     `json:"id"`
	ControlID        string     `json:"controlId"`
	ControlVersion   string     `json:"controlVersion"`
	PolicyVersion    string     `json:"policyVersion"`
	FileVersion      string     `json:"fileVersion"`
	ExpiresAt        *time.Time `json:"expiresAt,omitempty"`
	Summary          string     `json:"summary"`
	RequiredElements []string   `json:"requiredElements,omitempty"`
}

type Evidence struct {
	ID                string     `json:"id"`
	ControlID         string     `json:"controlId"`
	AttachmentID      string     `json:"attachmentId"`
	AttachmentVersion string     `json:"attachmentVersion"`
	ControlVersion    string     `json:"controlVersion"`
	PolicyVersion     string     `json:"policyVersion"`
	SubmittedAt       time.Time  `json:"submittedAt"`
	ExpiresAt         *time.Time `json:"expiresAt,omitempty"`
	CoveredElements   []string   `json:"coveredElements,omitempty"`
	Note              string     `json:"note,omitempty"`
}

type Issue struct {
	ID            string      `json:"id"`
	Kind          Outcome     `json:"kind"`
	Status        IssueStatus `json:"status"`
	Summary       string      `json:"summary"`
	Fingerprint   string      `json:"fingerprint"`
	Occurrences   int         `json:"occurrences"`
	FirstDetected time.Time   `json:"firstDetectedAt"`
	LastObserved  time.Time   `json:"lastObservedAt"`
	ClosedAt      *time.Time  `json:"closedAt,omitempty"`
	ClosureBasis  string      `json:"closureBasis,omitempty"`
	ReopenBasis   string      `json:"reopenBasis,omitempty"`
}

type Control struct {
	ID                 string       `json:"id"`
	Clause             string       `json:"clause"`
	Title              string       `json:"title"`
	Version            string       `json:"version"`
	AttachmentID       string       `json:"attachmentId,omitempty"`
	SupplementDeadline *time.Time   `json:"supplementDeadline,omitempty"`
	Outcome            Outcome      `json:"outcome"`
	Binding            BindingCheck `json:"binding"`
	Issue              *Issue       `json:"issue,omitempty"`
}

type ScanFinding struct {
	ControlID string  `json:"controlId"`
	Kind      Outcome `json:"kind"`
	Counted   bool    `json:"counted"`
	Reason    string  `json:"reason,omitempty"`
}

type Scan struct {
	ID             string        `json:"id"`
	StartedAt      time.Time     `json:"startedAt"`
	NewIssues      int           `json:"newIssues"`
	ChangedIssues  int           `json:"changedIssues"`
	ExistingIssues int           `json:"existingIssues"`
	IgnoredClosed  int           `json:"ignoredClosedIssues"`
	ResolvedIssues int           `json:"resolvedIssues"`
	Findings       []ScanFinding `json:"findings"`
}

type PermissionBasis struct {
	ControlID   string    `json:"controlId"`
	Version     string    `json:"version"`
	SubmitRoles []string  `json:"submitRoles"`
	AppealRoles []string  `json:"appealRoles"`
	DecideRoles []string  `json:"decideRoles"`
	Basis       string    `json:"basis"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type SupplementalResult struct {
	ID                 string     `json:"id"`
	ControlID          string     `json:"controlId"`
	AttachmentID       string     `json:"attachmentId,omitempty"`
	EvidenceID         string     `json:"evidenceId,omitempty"`
	SubmittedBy        string     `json:"submittedBy"`
	SubmittedAt        time.Time  `json:"submittedAt"`
	Result             string     `json:"result"`
	PreviousOutcome    Outcome    `json:"previousOutcome"`
	CurrentOutcome     Outcome    `json:"currentOutcome"`
	Reopened           bool       `json:"reopened"`
	AffectedControlIDs []string   `json:"affectedControlIds"`
	Reasons            []string   `json:"reasons,omitempty"`
	PreviousDeadline   *time.Time `json:"previousDeadline,omitempty"`
	CurrentDeadline    *time.Time `json:"currentDeadline,omitempty"`
}

type AppealStatus string

const (
	AppealPending  AppealStatus = "pending"
	AppealGranted  AppealStatus = "granted"
	AppealRejected AppealStatus = "rejected"
)

type Appeal struct {
	ID                string       `json:"id"`
	ControlID         string       `json:"controlId"`
	ControlVersion    string       `json:"controlVersion"`
	Reason            string       `json:"reason"`
	SubmittedBy       string       `json:"submittedBy"`
	SubmittedAt       time.Time    `json:"submittedAt"`
	Status            AppealStatus `json:"status"`
	RequestedOutcome  Outcome      `json:"requestedOutcome"`
	RequestedDeadline *time.Time   `json:"requestedDeadline,omitempty"`
	PreviousOutcome   Outcome      `json:"previousOutcome"`
	PreviousDeadline  *time.Time   `json:"previousDeadline,omitempty"`
	DecidedBy         string       `json:"decidedBy,omitempty"`
	DecidedAt         *time.Time   `json:"decidedAt,omitempty"`
	DecisionNote      string       `json:"decisionNote,omitempty"`
}

type AuditEvent struct {
	ID         string    `json:"id"`
	At         time.Time `json:"at"`
	Action     string    `json:"action"`
	ControlIDs []string  `json:"controlIds,omitempty"`
	Detail     string    `json:"detail,omitempty"`
}

type Workspace struct {
	SchemaVersion int          `json:"schemaVersion"`
	PolicyID      string       `json:"policyId"`
	PolicyVersion string       `json:"policyVersion"`
	Revision      int          `json:"revision"`
	Controls      []*Control   `json:"controls"`
	Attachments   []Attachment `json:"attachments"`
	Evidence      []Evidence   `json:"evidence"`
	Scans         []Scan       `json:"scans"`
	Appeals       []Appeal     `json:"appeals"`
	Audit         []AuditEvent `json:"audit"`
}

type PermissionDocument struct {
	SchemaVersion int               `json:"schemaVersion"`
	PolicyID      string            `json:"policyId"`
	Controls      []PermissionBasis `json:"controls"`
}

type SupplementalDocument struct {
	SchemaVersion int                  `json:"schemaVersion"`
	PolicyID      string               `json:"policyId"`
	Results       []SupplementalResult `json:"results"`
}
