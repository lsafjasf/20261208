// Package domain defines the core types of the manufacturing fault
// root-cause analysis system.
package domain

import "time"

// Severity levels follow the common factory line convention.
type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityCritical Severity = "critical"
)

// SeverityWeight maps a severity to a numeric contribution when scoring.
var SeverityWeight = map[Severity]float64{
	SeverityInfo:     0.5,
	SeverityWarning:  1.0,
	SeverityCritical: 2.0,
}

// LogRecord is a single manufacturing log line.
type LogRecord struct {
	ID         string    `json:"id"`
	OccurredAt time.Time `json:"occurred_at"`
	IngestedAt time.Time `json:"ingested_at,omitempty"`
	DeviceID   string    `json:"device_id"`
	BatchID    string    `json:"batch_id"`
	Shift      string    `json:"shift"`
	FaultCode  string    `json:"fault_code"`
	Severity   Severity  `json:"severity"`
	Source     string    `json:"source,omitempty"`
}

// CandidateKey identifies a hypothesis by the three co-varying metadata
// dimensions plus the observed fault code.
type CandidateKey struct {
	DeviceID  string `json:"device_id"`
	BatchID   string `json:"batch_id"`
	Shift     string `json:"shift"`
	FaultCode string `json:"fault_code"`
}

// WindowStat aggregates one fault code inside a single time window.
type WindowStat struct {
	WindowStart time.Time `json:"window_start"`
	WindowEnd   time.Time `json:"window_end"`
	Count       int       `json:"count"`
	Critical    int       `json:"critical"`
	RecordIDs   []string  `json:"record_ids"`
}

// Candidate is an aggregated root-cause hypothesis spanning one or more
// time windows for one device/batch/shift/fault combination.
type Candidate struct {
	Key       CandidateKey `json:"key"`
	Windows   []WindowStat `json:"windows"`
	Count     int          `json:"count"`
	Critical  int          `json:"critical"`
	FirstSeen time.Time    `json:"first_seen"`
	LastSeen  time.Time    `json:"last_seen"`
	Score     float64      `json:"score"`

	// Excluded is true while a manual exclusion reason currently applies.
	Excluded bool `json:"excluded"`
	// ExclusionReason is the most recent applicable exclusion rationale.
	ExclusionReason string `json:"exclusion_reason,omitempty"`
	// ReIncluded records that new evidence overrode an earlier exclusion.
	ReIncluded bool `json:"reincluded,omitempty"`
	// Backfilled marks candidates whose evidence arrived out of order or
	// originated from a local mock replay.
	Backfilled bool `json:"backfilled,omitempty"`
}

// Candidate status values used in reports and CLI output.
const (
	StatusRootCause  = "root_cause"
	StatusSuppressed = "suppressed"
	StatusExcluded   = "excluded"
	StatusReincluded = "reincluded"
	StatusLowSample  = "low_sample"
	StatusReplayOnly = "replay_only"
)

// Exclusion preserves a manual "ruled out" rationale. Exclusions are never
// overwritten; re-inclusion only adds an evaluation trail.
type Exclusion struct {
	ID           string       `json:"id"`
	Key          CandidateKey `json:"key"`
	Reason       string       `json:"reason"`
	Operator     string       `json:"operator"`
	CreatedAt    time.Time    `json:"created_at"`
	Round        int          `json:"round"`
	Active       bool         `json:"active"`
	ReIncludedAt time.Time    `json:"reincluded_at,omitempty"`
	NewEvidence  string       `json:"new_evidence,omitempty"`
}

// HypothesisChange records why the leading root-cause hypothesis moved.
type HypothesisChange struct {
	Round      int          `json:"round"`
	FaultCode  string       `json:"fault_code"`
	From       CandidateKey `json:"from,omitempty"`
	To         CandidateKey `json:"to"`
	Reason     string       `json:"reason"`
	ObservedAt time.Time    `json:"observed_at"`
}

// AnalysisVersion is an append-only snapshot produced by each analysis run.
type AnalysisVersion struct {
	Version      int                `json:"version"`
	Round        int                `json:"round"`
	CreatedAt    time.Time          `json:"created_at"`
	Candidates   []Candidate        `json:"candidates"`
	Changes      []HypothesisChange `json:"changes"`
	LowSampleMin int                `json:"low_sample_min"`
	Note         string             `json:"note,omitempty"`
}

// BackfillRecord explains how evidence that arrived late (or from replay)
// entered the evidence base.
type BackfillRecord struct {
	ID         string       `json:"id"`
	RecordID   string       `json:"record_id"`
	Key        CandidateKey `json:"key"`
	OccurredAt time.Time    `json:"occurred_at"`
	IngestedAt time.Time    `json:"ingested_at"`
	Origin     string       `json:"origin"` // "late_arrival" or "mock_replay"
	BatchID    string       `json:"batch_id,omitempty"`
	Round      int          `json:"round"`
}

// RepairRecord is a completed maintenance action. Once stored it is immutable
// and must never be rewritten by later analysis rounds.
type RepairRecord struct {
	ID          string    `json:"id"`
	DeviceID    string    `json:"device_id"`
	BatchID     string    `json:"batch_id"`
	Shift       string    `json:"shift"`
	FaultCode   string    `json:"fault_code"`
	Action      string    `json:"action"`
	CompletedAt time.Time `json:"completed_at"`
	RecordedAt  time.Time `json:"recorded_at"`
}
