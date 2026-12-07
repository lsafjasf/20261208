// Package domain defines the evidence-chain model for interview fragments.
//
// Every fragment is anchored by an evidence chain made of topic, person and
// time. Machine transcription output (with confidence) and human confirmed
// excerpts (with viewpoints) are intentionally modelled as separate records
// so that one can never silently overwrite the other.
package domain

import "time"

// Status describes whether a fragment already counts as evidence.
type Status string

const (
	// StatusActive means the fragment is accepted evidence.
	StatusActive Status = "active"
	// StatusPending means the fragment waits for human review and must not
	// replace any pre-existing evidence.
	StatusPending Status = "pending"
)

// ChainAnchor is the evidence chain: 主题(topic) + 人物(person) + 时间(time).
type ChainAnchor struct {
	Topic  string    `json:"topic"`
	Person string    `json:"person"`
	Time   time.Time `json:"time"`
}

// Span locates the fragment inside the source audio, in milliseconds.
type Span struct {
	StartMS int `json:"start_ms"`
	EndMS   int `json:"end_ms"`
}

// MachineTranscript is recomputable transcription output. It is the only
// record a re-transcription run is allowed to stage.
type MachineTranscript struct {
	Text          string    `json:"text"`
	RawText       string    `json:"raw_text"`
	Confidence    float64   `json:"confidence"`
	ModelVersion  string    `json:"model_version"`
	ComputedAt    time.Time `json:"computed_at"`
	RepeatEvents  int       `json:"repeat_events"`
	UnclearTokens int       `json:"unclear_tokens"`
}

// HumanExcerpt is a manually confirmed excerpt. When Locked is true it is
// preserved across re-transcription runs.
type HumanExcerpt struct {
	Text        string    `json:"text"`
	Viewpoint   string    `json:"viewpoint"`
	Reviewer    string    `json:"reviewer"`
	ConfirmedAt time.Time `json:"confirmed_at"`
	Locked      bool      `json:"locked"`
}

// Fragment is one interview segment. Pending holds an unreviewed
// re-transcription result while Machine remains the active evidence.
type Fragment struct {
	ID          string             `json:"id"`
	InterviewID string             `json:"interview_id"`
	Span        Span               `json:"span"`
	Anchor      ChainAnchor        `json:"anchor"`
	Status      Status             `json:"status"`
	Machine     *MachineTranscript `json:"machine,omitempty"`
	Pending     *MachineTranscript `json:"pending,omitempty"`
	Human       *HumanExcerpt      `json:"human,omitempty"`
}

// ChangeNotice is emitted when a locked human excerpt's underlying
// transcription changes after recomputation.
type ChangeNotice struct {
	FragmentID    string    `json:"fragment_id"`
	Kind          string    `json:"kind"`
	Reason        string    `json:"reason"`
	OldText       string    `json:"old_text,omitempty"`
	NewText       string    `json:"new_text"`
	NewConfidence float64   `json:"new_confidence"`
	ModelVersion  string    `json:"model_version"`
	CreatedAt     time.Time `json:"created_at"`
}

const (
	// NoticeSourceChanged marks that the recomputed source text differs.
	NoticeSourceChanged = "source_changed"
	// ReasonLowConfidenceLocked means confidence is below threshold and the
	// manual excerpt therefore stays locked.
	ReasonLowConfidenceLocked = "low_confidence_locked"
	// ReasonAwaitingReview means a confident but unreviewed result is staged.
	ReasonAwaitingReview = "awaiting_review"
)
