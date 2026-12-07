package smoke

import "time"

type RollbackCondition struct {
	Code   string `json:"code"`
	Step   string `json:"step,omitempty"`
	Detail string `json:"detail"`
}

type RollbackReport struct {
	Schema         string              `json:"schema"`
	RunID          string              `json:"run_id"`
	Service        string              `json:"service"`
	Version        string              `json:"version"`
	ShouldRollback bool                `json:"should_rollback"`
	Conditions     []RollbackCondition `json:"conditions"`
}

type Receipt struct {
	Schema               string    `json:"schema"`
	ReceiptID            string    `json:"receipt_id"`
	Service              string    `json:"service"`
	Version              string    `json:"version"`
	ReleaseID            string    `json:"release_id"`
	RunID                string    `json:"run_id"`
	Issued               bool      `json:"issued"`
	Passed               bool      `json:"passed"`
	IssuedAt             time.Time `json:"issued_at"`
	BaselineVersion      string    `json:"baseline_version,omitempty"`
	BaselineRunID        string    `json:"baseline_run_id,omitempty"`
	ProbeCount           int       `json:"probe_count"`
	SuccessCount         int       `json:"success_count"`
	TimeoutCount         int       `json:"timeout_count"`
	BusinessFailureCount int       `json:"business_failure_count"`
	Reasons              []string  `json:"reasons"`
	Checksum             string    `json:"checksum"`
}

type TrafficDecision struct {
	CurrentPercent int  `json:"current_percent"`
	TargetPercent  int  `json:"target_percent"`
	Expanded       bool `json:"expanded"`
}

type GateDecision struct {
	Schema    string          `json:"schema"`
	Allowed   bool            `json:"allowed"`
	CheckedAt time.Time       `json:"checked_at"`
	ReceiptID string          `json:"receipt_id,omitempty"`
	RunID     string          `json:"run_id,omitempty"`
	Service   string          `json:"service,omitempty"`
	Version   string          `json:"version,omitempty"`
	Reasons   []string        `json:"reasons"`
	Failures  []GateFailure   `json:"failures"`
	Traffic   TrafficDecision `json:"traffic"`
}

type Result struct {
	Report     RunReport
	Comparison ComparisonReport
	Failures   FailuresReport
	Rollback   RollbackReport
	Receipt    Receipt
	Baselines  BaselineHistory
	Files      map[string]string
}

const (
	FileRun        = "run.json"
	FileComparison = "baseline-comparison.json"
	FileFailures   = "failures.json"
	FileRollback   = "rollback.json"
	FileReceipt    = "receipt.json"
	FileBaselines  = "baselines.json"
	FileGate       = "gate-decision.json"
)
