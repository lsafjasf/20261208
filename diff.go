package recon

import "fmt"

// DiffSource identifies why two reports disagree.
type DiffSource string

const (
	SourceSnapshot   DiffSource = "snapshot"
	SourceCaliber    DiffSource = "caliber"
	SourceTimezone   DiffSource = "timezone"
	SourceGenerated  DiffSource = "generated_at"
	SourceValue      DiffSource = "value"
	SourceLateData   DiffSource = "late_data"
	SourceConsistent DiffSource = "consistent"
)

// DiffView is the rendered comparison of two reports for one metric.
// When Fallback is true the view was refused and RawQuery must be
// used instead; no estimated values are ever substituted.
type DiffView struct {
	Metric         string       `json:"metric"`
	Fallback       bool         `json:"fallback"`
	RawQuery       string       `json:"raw_query,omitempty"`
	FallbackReason string       `json:"fallback_reason,omitempty"`
	FilterScope    string       `json:"filter_scope,omitempty"`
	LastIngestedAt string       `json:"last_ingested_at,omitempty"`
	Delta          float64      `json:"delta"`
	Sources        []DiffSource `json:"sources"`
}

// Diff compares two reports of the same metric. Snapshot identity is
// checked first; caliber, timezone and generation time are then
// compared together. A missing filter scope or last-ingested time on
// either side falls back to the raw query.
func Diff(a, b Report) (DiffView, error) {
	if a.Metric != b.Metric {
		return DiffView{}, fmt.Errorf("metric mismatch: %q vs %q", a.Metric, b.Metric)
	}
	v := DiffView{Metric: a.Metric}

	if a.FilterScope == "" || b.FilterScope == "" {
		v.Fallback = true
		v.FallbackReason = "filter scope missing; refusing to estimate"
		v.RawQuery = a.RawQuery() + " | " + b.RawQuery()
		return v, nil
	}
	if a.LastIngestedAt == nil || b.LastIngestedAt == nil {
		v.Fallback = true
		v.FallbackReason = "last ingestion time missing; refusing to estimate"
		v.RawQuery = a.RawQuery() + " | " + b.RawQuery()
		return v, nil
	}
	if a.FilterScope != b.FilterScope {
		v.Fallback = true
		v.FallbackReason = "filter scopes differ; refusing to estimate"
		v.RawQuery = a.RawQuery() + " | " + b.RawQuery()
		return v, nil
	}

	v.FilterScope = a.FilterScope
	last := *a.LastIngestedAt
	if b.LastIngestedAt.After(last) {
		last = *b.LastIngestedAt
	}
	v.LastIngestedAt = last.UTC().Format("2006-01-02T15:04:05Z07:00")
	v.Delta = b.Value - a.Value

	// First question on any mismatch: are the two reports reading
	// different snapshots?
	if a.SnapshotID != b.SnapshotID {
		v.Sources = append(v.Sources, SourceSnapshot)
	}
	// Caliber, timezone and generation time are compared as a group.
	if a.Caliber != b.Caliber {
		v.Sources = append(v.Sources, SourceCaliber)
	}
	if a.Timezone != b.Timezone {
		v.Sources = append(v.Sources, SourceTimezone)
	}
	if !a.Generated.Equal(b.Generated) {
		v.Sources = append(v.Sources, SourceGenerated)
	}
	if a.Kind == KindSupplemental || b.Kind == KindSupplemental {
		v.Sources = append(v.Sources, SourceLateData)
	}
	if v.Delta != 0 && len(v.Sources) == 0 {
		v.Sources = append(v.Sources, SourceValue)
	}
	if len(v.Sources) == 0 {
		v.Sources = append(v.Sources, SourceConsistent)
	}
	return v, nil
}
