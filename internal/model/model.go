// Package model defines the core domain types for the batch import and
// repair pipeline. All row identities are scoped by attempt so that a
// repaired retry never reuses the old attempt's row numbers.
package model

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

// Decision is the rule-version driven disposition for a bad row.
type Decision string

const (
	// DecisionQuarantine isolates the row with its original bytes and makes
	// it eligible for repair and retry of failed items only.
	DecisionQuarantine Decision = "quarantine"
	// DecisionReject terminally rejects the row under the active rule version.
	DecisionReject Decision = "reject"
)

// IssueKind identifies why a row could not be committed.
type IssueKind string

const (
	IssueEncoding     IssueKind = "encoding_invalid"
	IssueDuplicatePK  IssueKind = "duplicate_pk"
	IssueMissingField IssueKind = "missing_field"
	IssueFieldCount   IssueKind = "field_count"
	IssueInvalidKey   IssueKind = "invalid_primary_key"
)

// Outcome is the per-row result of an import attempt.
type Outcome string

const (
	OutcomeCommitted   Outcome = "committed"
	OutcomeQuarantined Outcome = "quarantined"
	OutcomeRejected    Outcome = "rejected"
)

// AttemptPurpose distinguishes the original import from a repair retry.
type AttemptPurpose string

const (
	PurposeImport AttemptPurpose = "import"
	PurposeRetry  AttemptPurpose = "retry"
)

// IsolationStatus tracks the lifecycle of an isolated row.
type IsolationStatus string

const (
	StatusOpen     IsolationStatus = "open"
	StatusResolved IsolationStatus = "resolved"
)

// Issue describes one validation problem on a row.
type Issue struct {
	Kind    IssueKind `json:"kind"`
	Field   string    `json:"field,omitempty"`
	Message string    `json:"message"`
}

// RawRow is one physical source line preserved byte-for-byte. LineNo is the
// 1-based physical line number (the CSV header is line 1), matching editor
// line numbers in error reports.
type RawRow struct {
	LineNo    int      `json:"line_no"`
	Seq       int      `json:"seq"`
	Raw       []byte   `json:"-"`
	RawBase64 string   `json:"raw_base64,omitempty"`
	Fields    []string `json:"fields"`
	ParseErr  string   `json:"parse_error,omitempty"`
}

// RowResult is the outcome of a single row within one attempt.
type RowResult struct {
	RowKey       string         `json:"row_key"`
	BatchID      string         `json:"batch_id"`
	AttemptID    string         `json:"attempt_id"`
	Purpose      AttemptPurpose `json:"purpose"`
	LineNo       int            `json:"line_no"`
	Seq          int            `json:"seq"`
	PrimaryKey   string         `json:"primary_key,omitempty"`
	Outcome      Outcome        `json:"outcome"`
	Issues       []Issue        `json:"issues,omitempty"`
	RecordSHA256 string         `json:"record_sha256,omitempty"`
	RawSHA256    string         `json:"raw_sha256,omitempty"`
	EvidencePath string         `json:"evidence_path,omitempty"`
	OriginRowKey string         `json:"origin_row_key,omitempty"`
	OriginLineNo int            `json:"origin_line_no,omitempty"`
}

// CommittedRecord is a durable入库 row. The primary key has a unique index
// in the store, so a duplicate commit can never produce a second result.
type CommittedRecord struct {
	RowKey       string            `json:"row_key"`
	BatchID      string            `json:"batch_id"`
	AttemptID    string            `json:"attempt_id"`
	PrimaryKey   string            `json:"primary_key"`
	Fields       map[string]string `json:"fields"`
	RecordSHA256 string            `json:"record_sha256"`
	CommittedAt  time.Time         `json:"committed_at"`
}

// IsolatedRecord is a quarantined/rejected row. Its Raw bytes are immutable
// evidence: an encoding conversion failure never loses the original bytes,
// so a later import reproduces the exact same failure instead of washing it
// away.
type IsolatedRecord struct {
	RowKey       string          `json:"row_key"`
	BatchID      string          `json:"batch_id"`
	AttemptID    string          `json:"attempt_id"`
	RuleVersion  string          `json:"rule_version"`
	LineNo       int             `json:"line_no"`
	Seq          int             `json:"seq"`
	PrimaryKey   string          `json:"primary_key,omitempty"`
	Decision     Decision        `json:"decision"`
	Issues       []Issue         `json:"issues"`
	Raw          []byte          `json:"-"`
	RawBase64    string          `json:"raw_base64"`
	RawSHA256    string          `json:"raw_sha256"`
	EvidencePath string          `json:"evidence_path,omitempty"`
	Preview      string          `json:"preview,omitempty"`
	Status       IsolationStatus `json:"status"`
	ResolvedBy   string          `json:"resolved_by,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
}

// BatchResult summarizes one import or retry attempt.
type BatchResult struct {
	BatchID      string         `json:"batch_id"`
	SubmitKey    string         `json:"submit_key"`
	AttemptID    string         `json:"attempt_id"`
	Purpose      AttemptPurpose `json:"purpose"`
	RuleVersion  string         `json:"rule_version"`
	Header       []string       `json:"header,omitempty"`
	SourceName   string         `json:"source_name"`
	SourceSHA256 string         `json:"source_sha256"`
	TotalRows    int            `json:"total_rows"`
	Committed    int            `json:"committed"`
	Quarantined  int            `json:"quarantined"`
	Rejected     int            `json:"rejected"`
	RowResults   []RowResult    `json:"row_results"`
	StartedAt    time.Time      `json:"started_at"`
	FinishedAt   time.Time      `json:"finished_at"`
}

// SubmissionRecord is the idempotency ledger entry for one submitted file.
// Repeating the same SubmitKey returns the stored result and performs no
// second ingestion.
type SubmissionRecord struct {
	SubmitKey    string         `json:"submit_key"`
	BatchID      string         `json:"batch_id"`
	AttemptID    string         `json:"attempt_id"`
	Purpose      AttemptPurpose `json:"purpose"`
	SourceSHA256 string         `json:"source_sha256"`
	RuleVersion  string         `json:"rule_version"`
	Result       *BatchResult   `json:"result"`
	CreatedAt    time.Time      `json:"created_at"`
}

// RowKey returns the globally unique, attempt-scoped identity of a row.
func RowKey(batchID, attemptID string, lineNo int) string {
	return fmt.Sprintf("%s/%s/L%d", batchID, attemptID, lineNo)
}

// SHA256Hex returns the lowercase hex SHA-256 digest of data.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// RecordSHA256 pins the canonical content of a committed/fixed record. Fields
// are ordered according to the CSV header and joined with unit separators so
// the checksum is stable across JSON representations.
func RecordSHA256(header, fields []string) string {
	h := sha256.New()
	for i, col := range header {
		if i > 0 {
			h.Write([]byte{0x1f})
		}
		h.Write([]byte(col))
		h.Write([]byte{0x1e})
		value := ""
		if i < len(fields) {
			value = fields[i]
		}
		h.Write([]byte(value))
	}
	return hex.EncodeToString(h.Sum(nil))
}
