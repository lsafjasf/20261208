package domain

import "time"

// Direction is the qualitative trend of a metric inside a time window.
type Direction string

const (
	Up      Direction = "up"
	Down    Direction = "down"
	Flat    Direction = "flat"
	Missing Direction = "missing"
)

// Point is a single observation inside a data slice.
type Point struct {
	T time.Time `json:"t"`
	V float64   `json:"v"`
}

// Source records where a slice came from. Slice sources and manual
// revisions live in the same slice JSON file (see Slice).
type Source struct {
	Kind      string            `json:"kind"`
	Locator   string            `json:"locator"`
	FetchedAt time.Time         `json:"fetchedAt"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

// Revision is an immutable human modification applied to a slice.
// Revisions are append-only: they never erase prior values.
type Revision struct {
	ID        string    `json:"id"`
	At        time.Time `json:"at"`
	Author    string    `json:"author"`
	Reason    string    `json:"reason"`
	PointTime time.Time `json:"pointTime"`
	OldValue  *float64  `json:"oldValue,omitempty"`
	NewValue  float64   `json:"newValue"`
}

// Slice is a named, versioned data slice covering one metric and window.
// Every append creates a new version; deleted slices keep their history
// and are flagged Withdrawn rather than hard-deleted.
type Slice struct {
	ID         string     `json:"id"`
	Metric     string     `json:"metric"`
	Window     TimeWindow `json:"window"`
	Version    int        `json:"version"`
	Points     []Point    `json:"points"`
	Source     Source     `json:"source"`
	Revisions  []Revision `json:"revisions,omitempty"`
	Withdrawn  bool       `json:"withdrawn"`
	Supersedes string     `json:"supersedes,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// TimeWindow is the inclusive [Start, End) interval the data covers.
type TimeWindow struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Contains reports whether t falls inside the window.
func (w TimeWindow) Contains(t time.Time) bool {
	return !t.Before(w.Start) && t.Before(w.End)
}
