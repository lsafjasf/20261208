package smoke

import "time"

type BaselineProbe struct {
	Name       string `json:"name"`
	Outcome    string `json:"outcome"`
	StatusCode int    `json:"status_code,omitempty"`
	LatencyMS  int64  `json:"latency_ms"`
	BodyDigest string `json:"body_digest,omitempty"`
}

type AttemptRecord struct {
	Seq         int             `json:"seq"`
	Service     string          `json:"service"`
	Version     string          `json:"version"`
	RunID       string          `json:"run_id"`
	CompletedAt time.Time       `json:"completed_at"`
	Healthy     bool            `json:"healthy"`
	Seed        bool            `json:"seed"`
	Summary     Summary         `json:"summary"`
	Probes      []BaselineProbe `json:"probes"`
}

type BaselineHistory struct {
	Schema   string          `json:"schema"`
	NextSeq  int             `json:"next_seq"`
	Attempts []AttemptRecord `json:"attempts"`
}

type GateFailure struct {
	Code   string `json:"code"`
	Step   string `json:"step,omitempty"`
	Detail string `json:"detail"`
}

type ProbeComparison struct {
	Name              string `json:"name"`
	CurrentOutcome    string `json:"current_outcome"`
	BaselinePresent   bool   `json:"baseline_present"`
	BaselineOutcome   string `json:"baseline_outcome,omitempty"`
	BaselineStatus    int    `json:"baseline_status,omitempty"`
	BaselineLatencyMS int64  `json:"baseline_latency_ms,omitempty"`
	LatencyDeltaMS    int64  `json:"latency_delta_ms"`
	StatusChanged     bool   `json:"status_changed"`
	OutcomeChanged    bool   `json:"outcome_changed"`
	BodyDigestChanged bool   `json:"body_digest_changed"`
	UsedForGate       bool   `json:"used_for_gate"`
}

type OldVersionResult struct {
	Version     string          `json:"version"`
	RunID       string          `json:"run_id"`
	CompletedAt time.Time       `json:"completed_at"`
	Healthy     bool            `json:"healthy"`
	Summary     Summary         `json:"summary"`
	Probes      []BaselineProbe `json:"probes"`
	UsedForGate bool            `json:"used_for_gate"`
}

type ComparisonReport struct {
	Schema              string             `json:"schema"`
	RunID               string             `json:"run_id"`
	Service             string             `json:"service"`
	Version             string             `json:"version"`
	Seed                bool               `json:"seed"`
	BaselineSource      string             `json:"baseline_source"`
	BaselineVersion     string             `json:"baseline_version,omitempty"`
	BaselineRunID       string             `json:"baseline_run_id,omitempty"`
	BaselineHealthy     bool               `json:"baseline_healthy"`
	BaselineCompletedAt time.Time          `json:"baseline_completed_at,omitempty"`
	BaselineUsedForGate bool               `json:"baseline_used_for_gate"`
	Probes              []ProbeComparison  `json:"probes"`
	OldVersions         []OldVersionResult `json:"old_versions"`
	Passed              bool               `json:"passed"`
	GateFailures        []GateFailure      `json:"gate_failures"`
}

type RunReport struct {
	Schema      string       `json:"schema"`
	RunID       string       `json:"run_id"`
	Service     string       `json:"service"`
	Version     string       `json:"version"`
	ReleaseID   string       `json:"release_id"`
	Seed        bool         `json:"seed"`
	StartedAt   time.Time    `json:"started_at"`
	CompletedAt time.Time    `json:"completed_at"`
	Probes      []StepResult `json:"probes"`
	Summary     Summary      `json:"summary"`
	Passed      bool         `json:"passed"`
	Reasons     []string     `json:"reasons"`
}

type FailedStep struct {
	Step            string `json:"step"`
	Outcome         string `json:"outcome"`
	Timeout         bool   `json:"timeout"`
	BusinessFailure bool   `json:"business_failure"`
	StatusCode      int    `json:"status_code,omitempty"`
	LatencyMS       int64  `json:"latency_ms"`
	Error           string `json:"error,omitempty"`
}

type FailuresReport struct {
	Schema       string        `json:"schema"`
	RunID        string        `json:"run_id"`
	Service      string        `json:"service"`
	Version      string        `json:"version"`
	FailedSteps  []FailedStep  `json:"failed_steps"`
	GateFailures []GateFailure `json:"gate_failures"`
}
