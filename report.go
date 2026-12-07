package recon

import "time"

// VersionKind distinguishes an originally published report from a
// supplemental version created by late-arriving data.
type VersionKind string

const (
	KindPublished    VersionKind = "published"
	KindSupplemental VersionKind = "supplemental"
)

// Report is one metric reading as shown on a report. FilterScope and
// LastIngestedAt are optional on ingestion but mandatory for a diff
// view: a missing value must trigger a fallback to the raw query
// instead of being patched with an estimate.
type Report struct {
	ID         string      `json:"id"`
	Metric     string      `json:"metric"`
	Caliber    string      `json:"caliber"`  // 口径, e.g. "gross" / "net"
	Timezone   string      `json:"timezone"` // IANA name, e.g. "Asia/Shanghai"
	SnapshotID string      `json:"snapshot_id"`
	Generated  time.Time   `json:"generated_at"`
	Value      float64     `json:"value"`
	Version    int         `json:"version"`
	Kind       VersionKind `json:"kind"`

	FilterScope    string     `json:"filter_scope,omitempty"`
	LastIngestedAt *time.Time `json:"last_ingested_at,omitempty"`
}

// RawQuery returns the original query that produced the report. It is
// the fallback target whenever a diff view cannot be rendered safely.
func (r Report) RawQuery() string {
	return "metric=" + r.Metric +
		" caliber=" + r.Caliber +
		" tz=" + r.Timezone +
		" snapshot=" + r.SnapshotID +
		" report=" + r.ID
}
