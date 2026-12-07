// Package domain defines the immutable vocabulary and JSON shapes for the
// late-data / caliber / business-fluctuation attribution workflow.
package domain

import "time"

// Candidate causes are kept in a fixed batch order. The order is the seq
// order rendered in every explanation run: late data first, then caliber
// adjustment, then real business movement, and finally the open unresolved
// slot.
const (
	CauseLateData      = "late_data"
	CauseCaliberAdjust = "caliber_adjustment"
	CauseBusiness      = "business_fluctuation"
	CauseUnresolved    = "unresolved"
)

// Explanation statuses.
const (
	StatusGap       = "gap"       // no window+source evidence yet
	StatusSignal    = "signal"    // numeric residual points at the cause but evidence is missing
	StatusSupported = "supported" // at least one evidence hits window and source
)

// Case statuses.
const (
	CasePending   = "pending_review"
	CaseConfirmed = "confirmed"
)

// Run phases.
const (
	PhaseInitial  = "initial"
	PhaseBackfill = "backfill"
)

// Gate / history kinds.
const (
	HistoryDetected        = "detected"
	HistoryExplained       = "explained"
	HistoryConfirmAccepted = "confirm_accepted"
	HistoryConfirmRejected = "confirm_rejected"
)

// CauseOrder is the canonical per-batch explanation order.
var CauseOrder = []string{
	CauseLateData,
	CauseCaliberAdjust,
	CauseBusiness,
	CauseUnresolved,
}

// CauseTitles are the stable Chinese titles used in every run.
var CauseTitles = map[string]string{
	CauseLateData:      "迟到数据：部分事件记录延迟入库，窗口初值被低估",
	CauseCaliberAdjust: "统计口径调整：口径版本切换造成跨期不可比",
	CauseBusiness:      "实际业务起伏：活动、流量或季节性带来的真实变化",
	CauseUnresolved:    "证据不足：原因保持开放，案例回到待复核",
}

// RequiredSource is the single source dimension a human confirmation gate
// checks for each cause. Business movement may be backed by either the
// marketing calendar or the traffic report; the run records the source of
// the evidence that actually matches the window.
var RequiredSource = map[string]string{
	CauseLateData:      "ingest_pipeline",
	CauseCaliberAdjust: "caliber_registry",
	CauseBusiness:      "marketing_calendar",
	CauseUnresolved:    "",
}

// Record is one fact event. EventTime is when the business event happened;
// IngestTime is when the pipeline stored it. Window assignment always uses
// EventTime, while lateness is derived from IngestTime.
type Record struct {
	RecordID   string    `json:"record_id"`
	Metric     string    `json:"metric"`
	Source     string    `json:"source"`
	Status     string    `json:"status"`
	Value      float64   `json:"value"`
	EventTime  time.Time `json:"event_time"`
	IngestTime time.Time `json:"ingest_time"`

	// BatchID and SeqInBatch are only populated on the flattened store
	// records so each fact keeps its delivery provenance.
	BatchID    string `json:"batch_id,omitempty"`
	SeqInBatch int    `json:"seq_in_batch,omitempty"`
}

// Batch is one mock-feeder payload. The same batch may be delivered many
// times; ingestion is idempotent by RecordID.
type Batch struct {
	BatchID    string     `json:"batch_id"`
	Seq        int        `json:"seq"`
	Kind       string     `json:"kind"`
	Source     string     `json:"source"`
	ReceivedAt time.Time  `json:"received_at"`
	Note       string     `json:"note,omitempty"`
	Records    []Record   `json:"records"`
	Evidence   []Evidence `json:"evidence,omitempty"`
}

// Delivery is one ingestion attempt of a batch.
type Delivery struct {
	DeliverySeq      int       `json:"delivery_seq"`
	BatchID          string    `json:"batch_id"`
	Kind             string    `json:"kind"`
	Source           string    `json:"source"`
	DeliveredAt      time.Time `json:"delivered_at"`
	SentRecords      int       `json:"sent_records"`
	AcceptedRecords  int       `json:"accepted_records"`
	DuplicateRecords int       `json:"duplicate_records"`
}

// Caliber is a statistical definition version, effective by event time.
type Caliber struct {
	ID              string    `json:"id"`
	Seq             int       `json:"seq"`
	Version         int       `json:"version"`
	Name            string    `json:"name"`
	Metric          string    `json:"metric"`
	EffectiveFrom   time.Time `json:"effective_from"`
	IncludeStatuses []string  `json:"include_statuses,omitempty"`
	Description     string    `json:"description"`
	Source          string    `json:"source"`
}

// Evidence is an external fact that can support a cause. A confirmation gate
// only accepts evidence that hits both the case window and the cause source.
type Evidence struct {
	EvidenceID string    `json:"evidence_id"`
	Kind       string    `json:"kind"`
	Source     string    `json:"source"`
	WindowID   string    `json:"window_id"`
	OccurredAt time.Time `json:"occurred_at"`
	IngestedAt time.Time `json:"ingested_at"`
	Title      string    `json:"title"`
	Summary    string    `json:"summary"`
	RefIDs     []string  `json:"ref_ids,omitempty"`
	Weight     float64   `json:"weight,omitempty"`
}

// SourceAgg is the per-source breakdown inside a snapshot aggregate.
type SourceAgg struct {
	Source string  `json:"source"`
	Value  float64 `json:"value"`
	Count  int     `json:"count"`
}

// Agg is the window metric computed under one caliber.
type Agg struct {
	WindowID        string      `json:"window_id"`
	Metric          string      `json:"metric"`
	CaliberID       string      `json:"caliber_id"`
	Value           float64     `json:"value"`
	RecordCount     int         `json:"record_count"`
	LateRecordCount int         `json:"late_record_count"`
	LateValue       float64     `json:"late_value"`
	BySource        []SourceAgg `json:"by_source"`
	RecordIDs       []string    `json:"record_ids"`
}

// Snapshot is an immutable recomputation result. Old snapshots are never
// deleted or mutated; a backfill adds a new snapshot for the affected window.
type Snapshot struct {
	SnapshotID string    `json:"snapshot_id"`
	Seq        int       `json:"seq"`
	WindowID   string    `json:"window_id"`
	Metric     string    `json:"metric"`
	CaliberID  string    `json:"caliber_id"`
	ComputedAt time.Time `json:"computed_at"`
	Agg        Agg       `json:"agg"`
}

// Explanation is one ordered candidate inside a run.
type Explanation struct {
	Seq            int            `json:"seq"`
	Cause          string         `json:"cause"`
	Title          string         `json:"title"`
	Status         string         `json:"status"`
	Confidence     float64        `json:"confidence"`
	Score          float64        `json:"score"`
	Impact         float64        `json:"impact"`
	Direction      string         `json:"direction"`
	RequiredWindow string         `json:"required_window"`
	RequiredSource string         `json:"required_source"`
	Rationale      string         `json:"rationale"`
	EvidenceIDs    []string       `json:"evidence_ids"`
	Signals        map[string]any `json:"signals,omitempty"`
}

// Run is one ordered explanation pass for one window after a batch trigger.
type Run struct {
	RunID             string        `json:"run_id"`
	Seq               int           `json:"seq"`
	CreatedAt         time.Time     `json:"created_at"`
	WindowID          string        `json:"window_id"`
	Metric            string        `json:"metric"`
	TriggerBatchID    string        `json:"trigger_batch_id"`
	Phase             string        `json:"phase"`
	CaliberID         string        `json:"caliber_id"`
	PreviousCaliberID string        `json:"previous_caliber_id,omitempty"`
	SnapshotID        string        `json:"snapshot_id"`
	Baseline          float64       `json:"baseline"`
	Observed          float64       `json:"observed"`
	Deviation         float64       `json:"deviation"`
	Anomaly           bool          `json:"anomaly"`
	PrimaryCause      string        `json:"primary_cause"`
	Explanations      []Explanation `json:"explanations"`
}

// GateCheck records one cited evidence against the window/source gate.
type GateCheck struct {
	EvidenceID     string `json:"evidence_id"`
	Found          bool   `json:"found"`
	WindowHit      bool   `json:"window_hit"`
	SourceHit      bool   `json:"source_hit"`
	BothHit        bool   `json:"both_hit"`
	EvidenceWindow string `json:"evidence_window"`
	EvidenceSource string `json:"evidence_source"`
	Reason         string `json:"reason"`
}

// Gap records a failed confirmation attempt on a case.
type Gap struct {
	At                time.Time `json:"at"`
	ConfirmationID    string    `json:"confirmation_id"`
	Cause             string    `json:"cause"`
	CitedEvidenceIDs  []string  `json:"cited_evidence_ids"`
	MissingDimensions []string  `json:"missing_dimensions"`
	Detail            string    `json:"detail"`
}

// HistoryEvent is an append-only case timeline entry.
type HistoryEvent struct {
	At             time.Time `json:"at"`
	Kind           string    `json:"kind"`
	RunID          string    `json:"run_id,omitempty"`
	ConfirmationID string    `json:"confirmation_id,omitempty"`
	Note           string    `json:"note"`
}

// Case tracks one anomalous window+metric across runs and confirmations.
type Case struct {
	CaseID              string         `json:"case_id"`
	Metric              string         `json:"metric"`
	WindowID            string         `json:"window_id"`
	Status              string         `json:"status"`
	DetectedAt          time.Time      `json:"detected_at"`
	UpdatedAt           time.Time      `json:"updated_at"`
	Baseline            float64        `json:"baseline"`
	FirstRunID          string         `json:"first_run_id"`
	BeforeRunID         string         `json:"before_run_id"`
	AfterRunID          string         `json:"after_run_id"`
	CurrentRunID        string         `json:"current_run_id"`
	FixedCause          string         `json:"fixed_cause,omitempty"`
	FixedExplanationSeq int            `json:"fixed_explanation_seq,omitempty"`
	ConfirmationIDs     []string       `json:"confirmation_ids"`
	Gaps                []Gap          `json:"gaps"`
	History             []HistoryEvent `json:"history"`
}

// Confirmation is the separately saved evidence chain for one human decision.
// Re-confirmations get a new ID and point at the previous attempt.
type Confirmation struct {
	ConfirmationID        string      `json:"confirmation_id"`
	Seq                   int         `json:"seq"`
	Reconfirms            string      `json:"reconfirms,omitempty"`
	CaseID                string      `json:"case_id"`
	Reviewer              string      `json:"reviewer"`
	Note                  string      `json:"note"`
	SubmittedAt           time.Time   `json:"submitted_at"`
	RequestedCause        string      `json:"requested_cause"`
	ExplanationSeq        int         `json:"explanation_seq"`
	ExplanationTitle      string      `json:"explanation_title"`
	RequiredWindow        string      `json:"required_window"`
	RequiredSource        string      `json:"required_source"`
	Accepted              bool        `json:"accepted"`
	GateChecks            []GateCheck `json:"gate_checks"`
	QualifyingEvidenceIDs []string    `json:"qualifying_evidence_ids"`
	EvidenceChain         []Evidence  `json:"evidence_chain"`
	Gaps                  []string    `json:"gaps"`
	CaseStatusAfter       string      `json:"case_status_after"`
}

// Counters are the monotonic ID sequences persisted in the store.
type Counters struct {
	BatchSeq        int `json:"batch_seq"`
	DeliverySeq     int `json:"delivery_seq"`
	SnapshotSeq     int `json:"snapshot_seq"`
	RunSeq          int `json:"run_seq"`
	ConfirmationSeq int `json:"confirmation_seq"`
	CaseSeq         int `json:"case_seq"`
}

// Store is the complete JSON ledger.
type Store struct {
	SchemaVersion int                `json:"schema_version"`
	CreatedAt     time.Time          `json:"created_at"`
	UpdatedAt     time.Time          `json:"updated_at"`
	Counters      Counters           `json:"counters"`
	Baselines     map[string]float64 `json:"baselines"`
	Batches       []Batch            `json:"batches"`
	Deliveries    []Delivery         `json:"deliveries"`
	Records       []Record           `json:"records"`
	Calibers      []Caliber          `json:"calibers"`
	Evidence      []Evidence         `json:"evidence"`
	Snapshots     []Snapshot         `json:"snapshots"`
	Runs          []Run              `json:"runs"`
	Confirmations []Confirmation     `json:"confirmations"`
	Cases         []Case             `json:"cases"`
}

// ExplanationPair keeps before/after explanations side by side in one bundle.
type ExplanationPair struct {
	Cause  string      `json:"cause"`
	Before Explanation `json:"before"`
	After  Explanation `json:"after"`
}

// ComparisonBundle is the side-by-side before/after package for one case.
type ComparisonBundle struct {
	Case             *Case             `json:"case"`
	BeforeRun        *Run              `json:"before_run"`
	AfterRun         *Run              `json:"after_run"`
	BeforeSnapshot   *Snapshot         `json:"before_snapshot"`
	AfterSnapshot    *Snapshot         `json:"after_snapshot"`
	ExplanationPairs []ExplanationPair `json:"explanation_pairs"`
}

// ReportCounts mirrors the summary block of attribution_report.json.
type ReportCounts struct {
	Batches            int `json:"batches"`
	Deliveries         int `json:"deliveries"`
	Records            int `json:"records"`
	Snapshots          int `json:"snapshots"`
	Runs               int `json:"runs"`
	Confirmations      int `json:"confirmations"`
	Cases              int `json:"cases"`
	ConfirmedCases     int `json:"confirmed_cases"`
	PendingReviewCases int `json:"pending_review_cases"`
}

// Report is the top-level aggregated attribution report.
type Report struct {
	GeneratedAt time.Time          `json:"generated_at"`
	DataDir     string             `json:"data_dir"`
	Counts      ReportCounts       `json:"counts"`
	Deliveries  []Delivery         `json:"deliveries"`
	Cases       []ComparisonBundle `json:"cases"`
}

// CaseID builds the stable case identifier for a window and metric.
func CaseID(windowID, metric string) string {
	return "CASE-" + windowID + "_" + metric
}

// WindowIDOf returns the event-time day bucket identifier for a timestamp.
func WindowIDOf(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("2006-01-02")
}
