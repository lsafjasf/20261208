package domain

import "time"

// Evidence is the source-side information that backs a record. It is the
// "来源证据": a bounded range and an optional free-form note from the source
// system. When any field changes, a previously confirmed extreme re-enters
// the candidate queue.
type Evidence struct {
	Source      string  `json:"source"`
	Min         float64 `json:"min"`
	Max         float64 `json:"max"`
	Note        string  `json:"note,omitempty"`
	Fingerprint string  `json:"fingerprint"`
}

// Record is one immutable input observation. The original value is always
// retained even after a suggested fix is applied.
type Record struct {
	ID       string   `json:"id"`
	Field    string   `json:"field"`
	Original Number   `json:"original"`
	Evidence Evidence `json:"evidence"`
	SeenAt   string   `json:"seenAt"`
}

// Reason codes explain why a value is a candidate.
const (
	ReasonNonFinite     = "non_finite"
	ReasonMissing       = "missing"
	ReasonMAD           = "modified_z_outlier"
	ReasonIQR           = "iqr_outlier"
	ReasonEvidenceRange = "evidence_out_of_range"
)

// StatsSnapshot captures the historical distribution basis for a field.
type StatsSnapshot struct {
	Field  string  `json:"field"`
	N      int     `json:"n"`
	Median float64 `json:"median"`
	MAD    float64 `json:"mad"`
	Q1     float64 `json:"q1"`
	Q3     float64 `json:"q3"`
	IQR    float64 `json:"iqr"`
	Mean   float64 `json:"mean"`
	SmallN bool    `json:"smallN"`
}

// Candidate is an unconfirmed extreme value awaiting a human reason.
type Candidate struct {
	RecordID  string        `json:"recordId"`
	Field     string        `json:"field"`
	Value     Number        `json:"value"`
	Reasons   []string      `json:"reasons"`
	Stats     StatsSnapshot `json:"stats"`
	Evidence  Evidence      `json:"evidence"`
	Suggested *Number       `json:"suggested,omitempty"`
	FirstSeen string        `json:"firstSeen"`
	LastSeen  string        `json:"lastSeen"`
	TimesSeen int           `json:"timesSeen"`
	Requeued  bool          `json:"requeued"`
}

// Confirmation records the human decision about an extreme value.
type Confirmation struct {
	RecordID       string `json:"recordId"`
	Decision       string `json:"decision"`
	Reason         string `json:"reason"`
	ConfirmedValue Number `json:"confirmedValue"`
	EvidenceFP     string `json:"evidenceFingerprint"`
	At             string `json:"at"`
	Active         bool   `json:"active"`
}

// Decision values.
const (
	DecisionKeep  = "keep_real_extreme"
	DecisionFix   = "entry_error"
	DecisionDefer = "deferred"
)

// AppliedFix records a batch repair actually written to an output file.
type AppliedFix struct {
	RecordID string `json:"recordId"`
	From     Number `json:"from"`
	To       Number `json:"to"`
	Basis    string `json:"basis"`
	Round    int    `json:"round"`
	At       string `json:"at"`
}

// RoundReport summarizes one ingestion round and its diff versus the prior
// round, so reopening the store still allows comparison with the last round.
type RoundReport struct {
	Round             int                      `json:"round"`
	At                string                   `json:"at"`
	TotalRecords      int                      `json:"totalRecords"`
	NewCandidates     []string                 `json:"newCandidates"`
	Requeued          []string                 `json:"requeued"`
	CarriedCandidates []string                 `json:"carriedCandidates"`
	ConfirmedSkipped  []string                 `json:"confirmedSkipped"`
	Reopened          []string                 `json:"reopened"`
	AppliedFixes      []string                 `json:"appliedFixes"`
	StatsByField      map[string]StatsSnapshot `json:"statsByField"`
}

// State is the full JSON-persisted working set.
type State struct {
	Version       int                     `json:"version"`
	Round         int                     `json:"round"`
	UpdatedAt     string                  `json:"updatedAt"`
	Records       map[string]Record       `json:"records"`
	Candidates    map[string]Candidate    `json:"candidates"`
	Confirmations map[string]Confirmation `json:"confirmations"`
	AppliedFixes  map[string]AppliedFix   `json:"appliedFixes"`
	History       []RoundReport           `json:"history"`
}

// NewState returns an initialized empty state.
func NewState() *State {
	return &State{
		Version:       1,
		Records:       map[string]Record{},
		Candidates:    map[string]Candidate{},
		Confirmations: map[string]Confirmation{},
		AppliedFixes:  map[string]AppliedFix{},
		History:       []RoundReport{},
	}
}

// Clock allows deterministic timestamps in tests.
type Clock func() time.Time
