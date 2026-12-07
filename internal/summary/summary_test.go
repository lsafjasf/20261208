package summary

import (
	"testing"

	"summaryrank/internal/model"
	"summaryrank/internal/rank"
)

func profile() model.WeightProfile {
	return model.WeightProfile{
		ProfileID: "p",
		Weights:   model.Weights{Change: 0.4, Sample: 0.3, Evidence: 0.3},
		Scales: model.Scales{
			ChangeRef: 0.5, SampleRef: 100000, EvidenceVersionRef: 4,
			MinSampleSize: 500, MinEvidenceVersion: 2,
		},
	}
}

func TestLockOverridesConclusionAndPinHoldsSlot(t *testing.T) {
	metrics := []model.Metric{
		{ID: "m_a", Baseline: 1, Value: 1.2, HigherBetter: true, SampleSize: 100000,
			Evidence: model.Evidence{Version: 4, Status: "verified"}},
		{ID: "m_b", Baseline: 1, Value: 1.01, HigherBetter: true, SampleSize: 100000,
			Evidence: model.Evidence{Version: 4, Status: "verified"}},
		{ID: "m_pin", Baseline: 1, Value: 1.9, HigherBetter: true, SampleSize: 100000,
			Evidence: model.Evidence{Version: 4, Status: "verified"}},
	}
	paragraphs := []model.Paragraph{
		{ID: "p_a", Title: "A", MetricIDs: []string{"m_a"}, Conclusion: "auto A"},
		{ID: "p_pinned", Title: "Pinned", MetricIDs: []string{"m_pin"}, Conclusion: "draft pinned"},
		{ID: "p_b", Title: "B", MetricIDs: []string{"m_b"}, Conclusion: "auto B"},
	}
	locks := []model.Lock{
		{ParagraphID: "p_pinned", Title: "Pinned", Conclusion: "人工锁定结论",
			LockedBy: "管理层", LockedAt: "now", Reason: "固定", MetricIDs: []string{"m_pin"},
			PinPosition: true},
	}
	snap := model.Snapshot{
		RoundID: "r", WeightProfile: profile(),
		Metrics: metrics, Paragraphs: paragraphs, Locks: locks,
	}
	r := rank.Run("p", snap.WeightProfile.Weights, snap.WeightProfile.Scales, metrics)
	s := Build(snap, r, "now", nil)

	var pinned *ParagraphView
	for i := range s.Paragraphs {
		if s.Paragraphs[i].ParagraphID == "p_pinned" {
			pinned = &s.Paragraphs[i]
			if pinned.Rank != 1 {
				t.Fatalf("pinned slot rank = %d, want 1 (its score-rank slot held fixed)", pinned.Rank)
			}
			if pinned.Conclusion != "人工锁定结论" {
				t.Fatalf("locked conclusion overwritten: %q", pinned.Conclusion)
			}
			if !pinned.Locked || !pinned.PinPosition {
				t.Fatal("pinned lock flags not set")
			}
		}
	}
	if pinned == nil {
		t.Fatal("pinned paragraph missing")
	}
}

func TestNonPinnedLockStillReorders(t *testing.T) {
	metrics := []model.Metric{
		{ID: "m_high", Baseline: 1, Value: 1.5, HigherBetter: true, SampleSize: 100000,
			Evidence: model.Evidence{Version: 4, Status: "verified"}},
		{ID: "m_low", Baseline: 1, Value: 1.01, HigherBetter: true, SampleSize: 100000,
			Evidence: model.Evidence{Version: 4, Status: "verified"}},
	}
	paragraphs := []model.Paragraph{
		{ID: "p_low", Title: "Low", MetricIDs: []string{"m_low"}, Conclusion: "auto low"},
		{ID: "p_lock", Title: "Lock", MetricIDs: []string{"m_high"}, Conclusion: "auto high draft"},
	}
	locks := []model.Lock{
		{ParagraphID: "p_lock", Title: "Lock", Conclusion: "锁定归因",
			LockedBy: "负责人", LockedAt: "now", Reason: "文案保护",
			MetricIDs: []string{"m_high"}, PinPosition: false},
	}
	snap := model.Snapshot{
		RoundID: "r", WeightProfile: profile(),
		Metrics: metrics, Paragraphs: paragraphs, Locks: locks,
	}
	r := rank.Run("p", snap.WeightProfile.Weights, snap.WeightProfile.Scales, metrics)
	s := Build(snap, r, "now", nil)
	if s.Paragraphs[0].ParagraphID != "p_lock" {
		t.Fatalf("non-pinned locked paragraph should reorder to rank 1, got %s", s.Paragraphs[0].ParagraphID)
	}
	if s.Paragraphs[0].Conclusion != "锁定归因" {
		t.Fatalf("locked conclusion = %q, want 锁定归因", s.Paragraphs[0].Conclusion)
	}
}
