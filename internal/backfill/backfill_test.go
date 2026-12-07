package backfill

import (
	"testing"

	"summaryrank/internal/model"
	"summaryrank/internal/summary"
)

func TestPlanDetectsChangedMetricsAndPreservesLocks(t *testing.T) {
	before := model.Snapshot{
		RoundID: "r1",
		Metrics: []model.Metric{
			{ID: "m_x", Baseline: 1, Value: 1.1, SampleSize: 1000,
				Evidence: model.Evidence{Version: 2, Status: "verified"}},
			{ID: "m_y", Baseline: 1, Value: 2.0, SampleSize: 1000,
				Evidence: model.Evidence{Version: 2, Status: "verified"}},
		},
		Locks: []model.Lock{
			{ParagraphID: "p_y", Conclusion: "锁定归因", PinPosition: false,
				LockedBy: "负责人", LockedAt: "t", Reason: "r", MetricIDs: []string{"m_y"}},
		},
	}
	after := before
	after.Metrics = []model.Metric{
		{ID: "m_x", Baseline: 1, Value: 1.1, SampleSize: 1000,
			Evidence: model.Evidence{Version: 2, Status: "verified"}},
		{ID: "m_y", Baseline: 1, Value: 2.5, SampleSize: 2000,
			Evidence: model.Evidence{Version: 3, Status: "verified"}},
	}
	after.Locks = before.Locks

	prev := []summary.ParagraphView{
		{ParagraphID: "p_y", Rank: 2, ContentSha256: "locksha", MetricIDs: []string{"m_y"}},
		{ParagraphID: "p_x", Rank: 1, ContentSha256: "xsha", MetricIDs: []string{"m_x"}},
	}
	cur := []summary.ParagraphView{
		{ParagraphID: "p_y", Rank: 1, ContentSha256: "locksha", Locked: true, MetricIDs: []string{"m_y"}},
		{ParagraphID: "p_x", Rank: 2, ContentSha256: "xsha", MetricIDs: []string{"m_x"}},
	}
	rep := Plan("bf-1", "reason", "now", before, after, prev, cur)

	if len(rep.ChangedMetricIDs) != 1 || rep.ChangedMetricIDs[0] != "m_y" {
		t.Fatalf("changed metrics = %v, want only m_y", rep.ChangedMetricIDs)
	}
	if rep.ReorderScope != "affected_slots_only" {
		t.Fatalf("scope = %q", rep.ReorderScope)
	}
	found := false
	for _, ch := range rep.ParagraphChanges {
		if ch.ParagraphID == "p_y" {
			found = true
			if ch.Status != "lock_preserved_reordered" {
				t.Fatalf("p_y status = %q", ch.Status)
			}
			if !ch.ConclusionPreserved {
				t.Fatal("locked conclusion must be preserved")
			}
		}
	}
	if !found {
		t.Fatal("p_y change record missing")
	}
	if len(rep.LockedConclusionsPreserved) != 1 ||
		rep.LockedConclusionsPreserved[0] != "p_y" {
		t.Fatalf("preserved locks = %v", rep.LockedConclusionsPreserved)
	}
}
