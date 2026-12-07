package domain

import "time"

// Snapshot freezes exact slice contents (including revisions) at one
// instant. Frozen slice files are copied under the snapshot directory so
// conclusions stay reproducible even if the live slice is withdrawn.
type Snapshot struct {
	ID         string                    `json:"id"`
	TakenAt    time.Time                 `json:"takenAt"`
	Slices     map[string]FrozenSliceRef `json:"slices"`
	SliceOrder []string                  `json:"sliceOrder"`
}

// FrozenSliceRef pins one slice version and its content hash.
type FrozenSliceRef struct {
	SliceID       string `json:"sliceId"`
	Version       int    `json:"version"`
	Withdrawn     bool   `json:"withdrawn"`
	ContentSHA256 string `json:"contentSha256"`
	Path          string `json:"path"`
}

// Trend is the computed direction and magnitude inside a window.
type Trend struct {
	Direction Direction `json:"direction"`
	Delta     float64   `json:"delta"`
	N         int       `json:"n"`
}

// ClaimStatus marks whether a claim is currently supportable.
type ClaimStatus string

const (
	Active      ClaimStatus = "active"
	Invalidated ClaimStatus = "invalidated"
	Conflicted  ClaimStatus = "conflicted"
	NoEvidence  ClaimStatus = "no_evidence"
)

// Claim binds one assertion to the exact method, time window and
// snapshot that produced it. Claims are immutable once written.
type Claim struct {
	ID            string      `json:"id"`
	Metric        string      `json:"metric"`
	Method        string      `json:"method"`
	Window        TimeWindow  `json:"window"`
	Trend         Trend       `json:"trend"`
	SnapshotID    string      `json:"snapshotId"`
	SliceID       string      `json:"sliceId"`
	SliceVersion  int         `json:"sliceVersion"`
	Status        ClaimStatus `json:"status"`
	ConflictOf    string      `json:"conflictOf,omitempty"`
	InvalidReason string      `json:"invalidReason,omitempty"`
	CreatedAt     time.Time   `json:"createdAt"`
}

// Report is a versioned document. New data always creates a new report
// version; existing report files are never rewritten.
type Report struct {
	ID         string     `json:"id"`
	Version    int        `json:"version"`
	SnapshotID string     `json:"snapshotId"`
	Window     TimeWindow `json:"window"`
	ClaimIDs   []string   `json:"claimIds"`
	CreatedAt  time.Time  `json:"createdAt"`
	Note       string     `json:"note,omitempty"`
}
