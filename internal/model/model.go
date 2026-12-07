package model

// Source describes one registered input dataset. The JSON registry is keyed
// by Source.ID so every entry can be restored by its original key.
type Source struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	KeyField string `json:"key_field"`
	Side     string `json:"side"` // "left" or "right"
}

// SourceGrant is the per-source permission of a role.
type SourceGrant struct {
	Access       string   `json:"access"` // "full" or "redact"
	RedactFields []string `json:"redact_fields,omitempty"`
}

// RolePermission is keyed by role in permissions.json.
type RolePermission struct {
	Role    string                 `json:"role"`
	Sources map[string]SourceGrant `json:"sources"`
}

// ExceptionRule is keyed by the original join key in exceptions.json.
type ExceptionRule struct {
	JoinKey   string `json:"join_key"`
	Action    string `json:"action"` // "flag" or "quarantine"
	Reason    string `json:"reason"`
	CreatedBy string `json:"created_by"`
}

// Approval records a manually accepted join multiplier, including the
// rationale (依据) and reviewer (复核人). Keyed by join id.
type Approval struct {
	JoinID             string  `json:"join_id"`
	AcceptedMultiplier float64 `json:"accepted_multiplier"`
	Rationale          string  `json:"rationale"`
	Reviewer           string  `json:"reviewer"`
	ApprovedAt         string  `json:"approved_at"`
	ExpiresAt          string  `json:"expires_at,omitempty"`
}

// Record is one source row with stable identity and pre-extracted join key.
type Record struct {
	SourceID string         `json:"source_id"`
	RecordID string         `json:"record_id"`
	Key      string         `json:"key"`
	Fields   map[string]any `json:"fields"`
}

// RecordRef points back to an original source record.
type RecordRef struct {
	Source      string `json:"source"`
	RecordID    string `json:"record_id"`
	OriginalKey string `json:"original_key"`
}

// Interval is the estimated acceptable row-count range.
type Interval struct {
	Lower int `json:"lower"`
	Upper int `json:"upper"`
}
