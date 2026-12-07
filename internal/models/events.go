package models

import "time"

// AccessEvent is one entry in the immutable access trail. Records are only
// ever appended; there is deliberately no delete or update operation.
type AccessEvent struct {
	Seq         int64       `json:"seq"`
	At          time.Time   `json:"at"`
	ActorID     string      `json:"actorId"`
	ActorRole   Role        `json:"actorRole"`
	Action      string      `json:"action"`
	Granularity Granularity `json:"granularity,omitempty"`
	Target      string      `json:"target,omitempty"`
	Allowed     bool        `json:"allowed"`
	Reason      string      `json:"reason,omitempty"`
}

// AuthChangeEvent records a permission/authorization change. Every change
// bumps the permission version, which is what invalidates old caches and
// forces previously exported summaries to be re-authorized.
type AuthChangeEvent struct {
	Seq         int64     `json:"seq"`
	At          time.Time `json:"at"`
	ActorID     string    `json:"actorId"`
	TargetID    string    `json:"targetId"`
	OldRole     Role      `json:"oldRole,omitempty"`
	NewRole     Role      `json:"newRole,omitempty"`
	GrantExport bool      `json:"grantExport"`
	GrantDetail bool      `json:"grantDetail"`
	NewVersion  int64     `json:"newVersion"`
	Reason      string    `json:"reason,omitempty"`
}

// IntervalResult is the persisted output of an aggregation. When the sample
// is too small, exact values are withheld and only a coarse band is stored,
// and drill-down details are never attached.
type IntervalResult struct {
	Seq         int64       `json:"seq"`
	At          time.Time   `json:"at"`
	RequesterID string      `json:"requesterId"`
	Period      string      `json:"period"`
	GroupID     string      `json:"groupId,omitempty"`
	Granularity Granularity `json:"granularity"`
	SampleSize  int         `json:"sampleSize"`
	Sparse      bool        `json:"sparse"`
	Band        string      `json:"band,omitempty"`
	Lower       *float64    `json:"lower,omitempty"`
	Upper       *float64    `json:"upper,omitempty"`
	Mean        *float64    `json:"mean,omitempty"`
	WeakTopics  []TopicGap  `json:"weakTopics,omitempty"`
	DrillDown   any         `json:"drillDown,omitempty"`
}

// TopicGap is an aggregate weak point. Topic names are aggregate-level only;
// no student identity is included.
type TopicGap struct {
	Topic       string  `json:"topic"`
	AverageGap  float64 `json:"averageGap"`
	StudentsHit int     `json:"studentsHit"`
}
