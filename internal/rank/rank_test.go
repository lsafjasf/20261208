package rank

import (
	"math"
	"testing"

	"summaryrank/internal/model"
)

func testWeights() model.Weights {
	return model.Weights{Change: 0.4, Sample: 0.3, Evidence: 0.3}
}

func testScales() model.Scales {
	return model.Scales{
		ChangeRef:          0.5,
		SampleRef:          100000,
		EvidenceVersionRef: 4,
		MinSampleSize:      500,
		MinEvidenceVersion: 2,
	}
}

func approx(a, b float64) bool {
	return math.Abs(a-b) < 1e-7
}

func TestRunGoldenScores(t *testing.T) {
	metrics := []model.Metric{
		{ID: "m_cs", Name: "客服", Baseline: 18, Value: 15.2, HigherBetter: false,
			SampleSize: 240000, Evidence: model.Evidence{Version: 4, Status: "verified"}},
		{ID: "m_conv", Name: "转化", Baseline: 0.021, Value: 0.0256, HigherBetter: true,
			SampleSize: 186000, Evidence: model.Evidence{Version: 3, Status: "verified"}},
		{ID: "m_refund", Name: "退款", Baseline: 0.032, Value: 0.0419, HigherBetter: false,
			SampleSize: 96000, Evidence: model.Evidence{Version: 2, Status: "verified"}},
		{ID: "m_live", Name: "直播", Baseline: 500000, Value: 830000, HigherBetter: true,
			SampleSize: 12000, Evidence: model.Evidence{Version: 2, Status: "verified"}},
	}
	r := Run("p", testWeights(), testScales(), metrics)
	want := map[string]float64{
		"m_cs":     0.7244444444444444,
		"m_conv":   0.7002380952380952,
		"m_refund": 0.6964362857635511,
	}
	for _, it := range r.Included {
		if w, ok := want[it.MetricID]; ok && !approx(it.Score, w) {
			t.Errorf("%s score = %.16f, want %.16f", it.MetricID, it.Score, w)
		}
	}
	live, _ := r.ScoreOf("m_live")
	if got := r.Included[0].MetricID; got != "m_live" {
		t.Fatalf("top metric = %s, want m_live (highest score in this fixture)", got)
	}
	if live < 0.794752 || live > 0.794754 {
		t.Fatalf("m_live score = %.16f, want ~0.7947528336", live)
	}
}

func TestGatesExcludeTinyAndDeprecated(t *testing.T) {
	metrics := []model.Metric{
		{ID: "tiny", Baseline: 1, Value: 2, HigherBetter: true, SampleSize: 48,
			Evidence: model.Evidence{Version: 1, Status: "draft"}},
		{ID: "deprecated", Baseline: 1, Value: 1.8, HigherBetter: true, SampleSize: 300000,
			Evidence: model.Evidence{Version: 1, Status: "deprecated"}},
		{ID: "ok", Baseline: 1, Value: 1.1, HigherBetter: true, SampleSize: 1000,
			Evidence: model.Evidence{Version: 2, Status: "verified"}},
	}
	r := Run("p", testWeights(), testScales(), metrics)
	if len(r.Excluded) != 2 {
		t.Fatalf("excluded count = %d, want 2", len(r.Excluded))
	}
	exIDs := map[string]bool{}
	for _, it := range r.Excluded {
		exIDs[it.MetricID] = true
		if len(it.ExcludeReasons) == 0 {
			t.Errorf("%s has no exclude reasons", it.MetricID)
		}
	}
	if !exIDs["tiny"] || !exIDs["deprecated"] {
		t.Fatalf("excluded = %v, want tiny and deprecated", exIDs)
	}
	if len(r.Included) != 1 || r.Included[0].MetricID != "ok" {
		t.Fatalf("included = %v, want only ok", r.Included)
	}
}

func TestChangeFactorCapsAtReference(t *testing.T) {
	if f := changeFactor(0.519, 0.5); !approx(f, 1.0) {
		t.Fatalf("capped change factor = %v, want 1", f)
	}
	if f := changeFactor(0.15555555555555559, 0.5); !approx(f, 0.31111111111111117) {
		t.Fatalf("change factor = %v", f)
	}
}

func TestSampleFactorLogSaturates(t *testing.T) {
	if f := sampleFactor(96000, 100000); !approx(f, 0.9964542858785037) {
		t.Fatalf("sample factor = %v", f)
	}
	if f := sampleFactor(186000, 100000); f != 1.0 {
		t.Fatalf("saturated sample factor = %v, want 1", f)
	}
}
