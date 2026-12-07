package weights

import (
	"testing"

	"summaryrank/internal/model"
	"summaryrank/internal/store"
)

func TestNormalize(t *testing.T) {
	w := Normalize(model.RawWeights{Change: 4, Sample: 3, Evidence: 3})
	if w.Change != 0.4 || w.Sample != 0.3 || w.Evidence != 0.3 {
		t.Fatalf("normalize = %+v", w)
	}
}

func TestReplayProfileFromConfig(t *testing.T) {
	var p model.WeightProfile
	if err := store.LoadJSON("../../config/weights.json", &p); err != nil {
		t.Skipf("config not available: %v", err)
	}
	if err := Replay(p); err != nil {
		t.Fatalf("replay failed: %v", err)
	}
}

func TestReplayDetectsTamperedStep(t *testing.T) {
	p := model.WeightProfile{
		InitialRawWeights: model.RawWeights{Change: 8, Sample: 1, Evidence: 1},
		Steps: []model.WeightStep{{
			Seq:       1,
			Factor:    "change",
			Delta:     -4,
			RawBefore: model.RawWeights{Change: 8, Sample: 1, Evidence: 1},
			RawAfter:  model.RawWeights{Change: 3, Sample: 1, Evidence: 1},
		}},
		RawWeights: model.RawWeights{Change: 3, Sample: 1, Evidence: 1},
		Weights:    Normalize(model.RawWeights{Change: 3, Sample: 1, Evidence: 1}),
	}
	if err := Replay(p); err == nil {
		t.Fatal("expected replay to reject inconsistent step")
	}
}
