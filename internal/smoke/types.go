package smoke

const (
	SchemaVersion = "smokecheck/v1"

	OutcomeSuccess               = "success"
	OutcomeTimeout               = "timeout"
	OutcomeBusinessFailure       = "business_failure"
	OutcomeTransportError        = "transport_error"
	OutcomeLatencyBudgetExceeded = "latency_budget_exceeded"
)

// ProbeSpec describes one read-only request. Only GET and HEAD are accepted.
type ProbeSpec struct {
	Name               string   `json:"name"`
	Method             string   `json:"method,omitempty"`
	URL                string   `json:"url"`
	TimeoutMS          int      `json:"timeout_ms,omitempty"`
	ExpectStatus       int      `json:"expect_status,omitempty"`
	ExpectBodyContains string   `json:"expect_body_contains,omitempty"`
	FailOnBodyContains []string `json:"fail_on_body_contains,omitempty"`
	MaxLatencyMS       int64    `json:"max_latency_ms,omitempty"`
}

type Config struct {
	Schema    string      `json:"schema,omitempty"`
	Service   string      `json:"service"`
	Version   string      `json:"version"`
	ReleaseID string      `json:"release_id"`
	Probes    []ProbeSpec `json:"probes"`
}

type Summary struct {
	Total                 int `json:"total"`
	Success               int `json:"success"`
	Timeout               int `json:"timeout"`
	BusinessFailure       int `json:"business_failure"`
	TransportError        int `json:"transport_error"`
	LatencyBudgetExceeded int `json:"latency_budget_exceeded"`
	Failed                int `json:"failed"`
}

type StepResult struct {
	Name            string `json:"name"`
	Method          string `json:"method"`
	URL             string `json:"url"`
	Outcome         string `json:"outcome"`
	StatusCode      int    `json:"status_code,omitempty"`
	LatencyMS       int64  `json:"latency_ms"`
	Timeout         bool   `json:"timeout"`
	BusinessFailure bool   `json:"business_failure"`
	BodyDigest      string `json:"body_digest,omitempty"`
	BodySample      string `json:"body_sample,omitempty"`
	BodyTruncated   bool   `json:"body_truncated,omitempty"`
	Error           string `json:"error,omitempty"`
}
