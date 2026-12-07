package recon

import (
	"testing"
	"time"
)

func baseReport() Report {
	ingested := time.Date(2026, 3, 9, 1, 0, 0, 0, time.UTC)
	return Report{
		ID:             "r1",
		Metric:         "sales",
		Caliber:        "gross",
		Timezone:       "Asia/Shanghai",
		SnapshotID:     "snap-1",
		Generated:      ingested,
		Value:          100,
		Version:        1,
		Kind:           KindPublished,
		FilterScope:    "day=2026-03-09",
		LastIngestedAt: &ingested,
	}
}

func TestDiffFallsBackWhenFilterScopeMissing(t *testing.T) {
	a := baseReport()
	b := baseReport()
	b.FilterScope = ""
	v, err := Diff(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Fallback || v.RawQuery == "" {
		t.Fatalf("expected fallback to raw query, got %+v", v)
	}
	if v.Delta != 0 {
		t.Fatalf("fallback must not carry estimated values, delta=%v", v.Delta)
	}
}

func TestDiffFallsBackWhenLastIngestedMissing(t *testing.T) {
	a := baseReport()
	b := baseReport()
	b.LastIngestedAt = nil
	v, err := Diff(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Fallback {
		t.Fatalf("expected fallback when last ingestion time missing, got %+v", v)
	}
}

func TestDiffFlagsSnapshotFirst(t *testing.T) {
	a := baseReport()
	b := baseReport()
	b.SnapshotID = "snap-2"
	b.Value = 140
	v, err := Diff(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if v.Fallback {
		t.Fatalf("unexpected fallback: %+v", v)
	}
	if v.Sources[0] != SourceSnapshot {
		t.Fatalf("snapshot divergence must be reported first, got %v", v.Sources)
	}
	if v.Delta != 40 {
		t.Fatalf("delta=%v, want 40", v.Delta)
	}
}

func TestDiffComparesCaliberTimezoneGeneratedTogether(t *testing.T) {
	a := baseReport()
	b := baseReport()
	b.Caliber = "net"
	b.Timezone = "UTC"
	b.Generated = b.Generated.Add(time.Hour)
	v, err := Diff(a, b)
	if err != nil {
		t.Fatal(err)
	}
	want := map[DiffSource]bool{SourceCaliber: true, SourceTimezone: true, SourceGenerated: true}
	got := map[DiffSource]bool{}
	for _, s := range v.Sources {
		got[s] = true
	}
	for s := range want {
		if !got[s] {
			t.Fatalf("missing source %s in %v", s, v.Sources)
		}
	}
}

func TestDiffConsistent(t *testing.T) {
	v, err := Diff(baseReport(), baseReport())
	if err != nil {
		t.Fatal(err)
	}
	if v.Fallback || len(v.Sources) != 1 || v.Sources[0] != SourceConsistent {
		t.Fatalf("expected consistent view, got %+v", v)
	}
	if v.FilterScope == "" || v.LastIngestedAt == "" {
		t.Fatalf("view must show filter scope and last ingestion time: %+v", v)
	}
}

func TestDiffRejectsDifferentMetrics(t *testing.T) {
	b := baseReport()
	b.Metric = "refunds"
	if _, err := Diff(baseReport(), b); err == nil {
		t.Fatal("expected metric mismatch error")
	}
}
