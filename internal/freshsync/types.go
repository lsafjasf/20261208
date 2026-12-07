package freshsync

import (
	"sort"
	"time"
)

type SourceStatus string

const (
	SourceHealthy SourceStatus = "healthy"
	SourceStale   SourceStatus = "stale"
)

type DownstreamKind string

const (
	KindChart DownstreamKind = "chart"
	KindQA    DownstreamKind = "qa"
	KindCron  DownstreamKind = "cronjob"
)

type RefreshStatus string

const (
	RefreshRequired  RefreshStatus = "refresh_required"
	RefreshScheduled RefreshStatus = "scheduled"
	RefreshDelivered RefreshStatus = "delivered"
	RefreshConfirmed RefreshStatus = "confirmed"
)

type ReceiptStatus string

const (
	ReceiptSucceeded ReceiptStatus = "succeeded"
	ReceiptFailed    ReceiptStatus = "failed"
)

type Record struct {
	ID        string    `json:"id"`
	Version   int64     `json:"version"`
	UpdatedAt time.Time `json:"updatedAt"`
	Value     float64   `json:"value,omitempty"`
	Label     string    `json:"label,omitempty"`
	Checksum  string    `json:"checksum,omitempty"`
}

type FetchPayload struct {
	SourceID    string    `json:"sourceId"`
	PublishedAt time.Time `json:"publishedAt"`
	Revision    int64     `json:"revision"`
	Records     []Record  `json:"records"`
}

type SourceSpec struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Kind             string `json:"kind"`
	ThresholdSeconds int64  `json:"freshnessThresholdSeconds"`
}

func (s SourceSpec) Threshold() time.Duration {
	return time.Duration(s.ThresholdSeconds) * time.Second
}

type SourceState struct {
	Spec             SourceSpec        `json:"spec"`
	LastPublishedAt  time.Time         `json:"lastPublishedAt"`
	LastFetchAt      *time.Time        `json:"lastFetchAt,omitempty"`
	SnapshotRevision int64             `json:"snapshotRevision"`
	Snapshot         map[string]Record `json:"snapshot"`
}

type Confirmation struct {
	ID                 string           `json:"id"`
	DownstreamID       string           `json:"downstreamId"`
	SourceID           string           `json:"sourceId"`
	ConfirmedAt        time.Time        `json:"confirmedAt"`
	Operator           string           `json:"operator"`
	ReceiptID          string           `json:"receiptId"`
	FromRevision       int64            `json:"fromRevision"`
	ToRevision         int64            `json:"toRevision"`
	HeldRecordVersions map[string]int64 `json:"heldRecordVersions"`
	Note               string           `json:"note,omitempty"`
}

type DownstreamEvent struct {
	At     time.Time `json:"at"`
	Type   string    `json:"type"`
	Detail string    `json:"detail,omitempty"`
}

type DownstreamState struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	Kind               DownstreamKind    `json:"kind"`
	SourceID           string            `json:"sourceId"`
	HeldRevision       int64             `json:"heldRevision"`
	HeldAt             time.Time         `json:"heldAt"`
	HeldRecordVersions map[string]int64  `json:"heldRecordVersions"`
	RefreshStatus      RefreshStatus     `json:"refreshStatus"`
	ScheduledAt        *time.Time        `json:"scheduledAt,omitempty"`
	LastRefreshAt      *time.Time        `json:"lastRefreshAt,omitempty"`
	LastReceiptID      string            `json:"lastReceiptId,omitempty"`
	Confirmation       *Confirmation     `json:"confirmation,omitempty"`
	Events             []DownstreamEvent `json:"events,omitempty"`
}

type SyncReceipt struct {
	ID                   string        `json:"id"`
	EventID              string        `json:"eventId"`
	Attempt              int           `json:"attempt"`
	SourceID             string        `json:"sourceId"`
	StartedAt            time.Time     `json:"startedAt"`
	FinishedAt           time.Time     `json:"finishedAt"`
	DurationMilliseconds int64         `json:"durationMilliseconds"`
	Status               ReceiptStatus `json:"status"`
	Mode                 string        `json:"mode"`
	TimeoutMilliseconds  int64         `json:"timeoutMilliseconds"`
	DelayMilliseconds    int64         `json:"delayMilliseconds,omitempty"`
	AddedRecordIDs       []string      `json:"addedRecordIds"`
	ChangedRecordIDs     []string      `json:"changedRecordIds"`
	UnchangedRecordIDs   []string      `json:"unchangedRecordIds"`
	PreservedRecordIDs   []string      `json:"preservedRecordIds"`
	SnapshotRevision     int64         `json:"snapshotRevision"`
	Error                string        `json:"error,omitempty"`
}

type Store struct {
	Sources       map[string]*SourceState     `json:"sources"`
	Downstreams   map[string]*DownstreamState `json:"downstreamObjects"`
	Receipts      []SyncReceipt               `json:"syncReceipts"`
	Confirmations []Confirmation              `json:"confirmations"`
}

func NewStore() *Store {
	return &Store{
		Sources:       make(map[string]*SourceState),
		Downstreams:   make(map[string]*DownstreamState),
		Receipts:      make([]SyncReceipt, 0),
		Confirmations: make([]Confirmation, 0),
	}
}

func (s *Store) SortedSources() []*SourceState {
	items := make([]*SourceState, 0, len(s.Sources))
	for _, source := range s.Sources {
		items = append(items, source)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Spec.ID < items[j].Spec.ID })
	return items
}

func (s *Store) SortedDownstreams() []*DownstreamState {
	items := make([]*DownstreamState, 0, len(s.Downstreams))
	for _, downstream := range s.Downstreams {
		items = append(items, downstream)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items
}
