package handoff

import (
	"encoding/json"
	"io"
)

// Status is the outcome of evaluating one scope item.
type Status string

const (
	StatusReady             Status = "ready"
	StatusPendingSupplement Status = "pending_supplement"
	StatusBlocked           Status = "blocked"
	StatusEscalated         Status = "escalated"
)

// Severity separates blockers from informational findings.
type Severity string

const (
	SeverityBlocker Severity = "blocker"
	SeverityWarning Severity = "warning"
	SeverityInfo    Severity = "info"
)

// Finding is a single auditable check result. Codes are stable so callers can
// consume the JSON machine-to-machine.
type Finding struct {
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
	Escalate bool     `json:"escalate,omitempty"`
	ItemID   string   `json:"item_id,omitempty"`
}

// AttachmentCheck reports whether the mock attachment service knows an
// attached artifact.
type AttachmentCheck struct {
	ID      string `json:"id"`
	Present bool   `json:"present"`
	Ref     string `json:"ref,omitempty"`
}

// ItemReport is the item-by-item verification result. Both tasks and
// documents appear here because both must be signed off.
type ItemReport struct {
	ID            string            `json:"id"`
	Kind          Kind              `json:"kind"`
	Title         string            `json:"title,omitempty"`
	Status        Status            `json:"status"`
	Complete      bool              `json:"complete"`
	Signed        bool              `json:"signed"`
	Findings      []Finding         `json:"findings"`
	Materials     []Material        `json:"replacement_materials"`
	Gaps          []Gap             `json:"gaps"`
	Attachments   []AttachmentCheck `json:"attachments,omitempty"`
	PendingReason string            `json:"pending_reason,omitempty"`
}

// Summary aggregates item statuses for a quick hand-off decision.
type Summary struct {
	Total     int `json:"total"`
	Ready     int `json:"ready"`
	Pending   int `json:"pending_supplement"`
	Blocked   int `json:"blocked"`
	Escalated int `json:"escalated"`
	Warnings  int `json:"warnings"`
}

// Report is the JSON document written by the CLI and returned by Evaluate.
type Report struct {
	HandoffID            string       `json:"handoff_id"`
	GeneratedAt          string       `json:"generated_at"`
	Now                  string       `json:"now"`
	EscalationWindowDays int          `json:"escalation_window_days"`
	OverallStatus        Status       `json:"overall_status"`
	CanProceed           bool         `json:"can_proceed"`
	Complete             bool         `json:"complete"`
	Summary              Summary      `json:"summary"`
	Items                []ItemReport `json:"items"`
	OrphanReceipts       []string     `json:"orphan_receipts,omitempty"`
	OrphanReplacements   []string     `json:"orphan_replacements,omitempty"`
	Warnings             []Finding    `json:"warnings,omitempty"`
}

// WriteJSON emits stable, indented JSON suitable for receipts and CI logs.
func (r Report) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}
