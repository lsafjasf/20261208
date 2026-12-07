package freshsync

import (
	"testing"
	"time"
)

func TestEvaluateMarksThresholdAtBoundaryAndListsSourcesSeparately(t *testing.T) {
	at := time.Unix(1_765_152_000, 0).UTC()
	source := &SourceState{
		Spec:             SourceSpec{ID: "source-sales", Name: "销售源", ThresholdSeconds: 60},
		LastPublishedAt:  at.Add(-60 * time.Second),
		SnapshotRevision: 1,
		Snapshot:         map[string]Record{"r1": {ID: "r1", Version: 1}},
	}
	downstream := NewDownstreamState(
		"chart-sales", "销售图", KindChart, "source-sales",
		at.Add(-60*time.Second), 1, map[string]int64{"r1": 1},
	)
	store := NewStore()
	store.Sources[source.Spec.ID] = source
	store.Downstreams[downstream.ID] = downstream

	report := Evaluate(store, at, "test-threshold")

	if len(report.Sources) != 1 || len(report.DownstreamObjects) != 1 {
		t.Fatalf("report must list source and downstream separately: %+v", report)
	}
	if !report.Sources[0].Stale || report.Sources[0].Status != SourceStale {
		t.Fatalf("age exactly at threshold should trigger stale: %+v", report.Sources[0])
	}
	if !report.DownstreamObjects[0].Stale {
		t.Fatalf("downstream depending on stale source must be marked stale: %+v", report.DownstreamObjects[0])
	}
	if report.Summary.OverallSyncComplete {
		t.Fatal("stale phase must not be reported as sync complete")
	}
}

func TestEvaluateKeepsDownstreamStaleAfterSourceSnapshotAdvances(t *testing.T) {
	at := time.Unix(1_765_152_100, 0).UTC()
	source := &SourceState{
		Spec:             SourceSpec{ID: "source-sales", ThresholdSeconds: 600},
		LastPublishedAt:  at,
		SnapshotRevision: 2,
		Snapshot:         map[string]Record{"r1": {ID: "r1", Version: 2}},
	}
	downstream := NewDownstreamState(
		"qa-sales", "销售问答", KindQA, "source-sales",
		at.Add(-time.Minute), 1, map[string]int64{"r1": 1},
	)
	downstream.Confirmation = &Confirmation{ToRevision: 1}
	store := NewStore()
	store.Sources[source.Spec.ID] = source
	store.Downstreams[downstream.ID] = downstream

	report := Evaluate(store, at, "after-source-sync")
	sourceReport := report.Sources[0]
	downstreamReport := report.DownstreamObjects[0]

	if sourceReport.Stale {
		t.Fatalf("recovered source should be healthy: %+v", sourceReport)
	}
	if downstreamReport.SyncComplete || downstreamReport.Confirmed {
		t.Fatalf("old confirmation for revision 1 must not complete revision 2: %+v", downstreamReport)
	}
	if !downstreamReport.Stale || downstreamReport.HeldRevision != 1 {
		t.Fatalf("downstream holding revision 1 must remain stale: %+v", downstreamReport)
	}
}
