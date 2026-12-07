package rehearse

import (
	"testing"

	"summaryrank/internal/model"
	"summaryrank/internal/store"
)

func loadMock(t *testing.T) ([]model.Metric, model.Scales) {
	t.Helper()
	var mf model.MetricFile
	if err := store.LoadJSON("../../testdata/mock/mock_metrics.json", &mf); err != nil {
		t.Skipf("mock data not available: %v", err)
	}
	scales := model.Scales{
		ChangeRef: 0.5, SampleRef: 100000, EvidenceVersionRef: 4,
		MinSampleSize: 500, MinEvidenceVersion: 2,
	}
	return mf.Metrics, scales
}

func findResult(rs []CandidateResult, id string) CandidateResult {
	for _, r := range rs {
		if r.CandidateID == id {
			return r
		}
	}
	return CandidateResult{}
}

func TestRehearseExcludesTrapsAndRecommendsBalanced(t *testing.T) {
	metrics, scales := loadMock(t)
	report := Run("2026-12-08T02:14:45+08:00", scales, metrics, DefaultCandidates())

	if report.RecommendedID != "cand_balanced" {
		t.Fatalf("recommended = %s, want cand_balanced", report.RecommendedID)
	}
	for _, res := range append([]CandidateResult{report.Baseline}, report.Candidates...) {
		if len(res.Excluded) != 2 {
			t.Fatalf("%s excluded = %v, want 2 traps", res.CandidateID, res.Excluded)
		}
		found := map[string]bool{}
		for _, id := range res.Excluded {
			found[id] = true
		}
		if !found["mock_big_tiny"] || !found["mock_huge_deprecated"] {
			t.Fatalf("%s missing trap exclusion: %v", res.CandidateID, res.Excluded)
		}
	}

	naive := findResult(report.Candidates, "cand_change_first")
	if naive.Order[0] != "mock_refund_spike" {
		t.Fatalf("naive top = %s, want mock_refund_spike (amplitude-first noise)", naive.Order[0])
	}
	balanced := findResult(report.Candidates, "cand_balanced")
	if balanced.Order[0] != "mock_cs_fast" {
		t.Fatalf("balanced top = %s, want mock_cs_fast", balanced.Order[0])
	}
	// 均衡权重把客服推上前、把退款尖峰压下，名次差符号必须体现这一方向。
	if balanced.RankDeltaVsBaseline["mock_cs_fast"] >= 0 {
		t.Fatalf("mock_cs_fast should move up, delta=%d", balanced.RankDeltaVsBaseline["mock_cs_fast"])
	}
	if balanced.RankDeltaVsBaseline["mock_refund_spike"] <= 0 {
		t.Fatalf("unexpected rank deltas: %+v", balanced.RankDeltaVsBaseline)
	}
}
