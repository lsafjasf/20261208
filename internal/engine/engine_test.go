package engine

import (
	"testing"

	"driftctl/internal/state"
	"driftctl/internal/weights"
)

func testWeights() weights.Weights {
	return weights.Weights{Default: 1, Sources: []string{"survey"}, Labels: []string{"pos", "neg"}}
}

func sample(id, group, label, batch string) state.Sample {
	return state.Sample{ID: id, Source: "survey", Group: group, Label: label, Weight: 1, Batch: batch, Active: true}
}

func ingest(t *testing.T, st *state.Store, w weights.Weights, id string, samples ...state.Sample) {
	t.Helper()
	if _, err := Apply(st, w, Batch{ID: id, Kind: KindIngest, Samples: samples}); err != nil {
		t.Fatalf("ingest %s: %v", id, err)
	}
}

func TestWithdrawRecomputesOnlyAffectedGroupsWithFreshDenominator(t *testing.T) {
	st := state.New()
	w := testWeights()
	ingest(t, st, w, "b1",
		sample("a1", "A", "pos", "b1"), sample("a2", "A", "neg", "b1"),
		sample("g1", "B", "pos", "b1"))
	ingest(t, st, w, "b2", sample("a3", "A", "pos", "b2"))
	groups, err := Apply(st, w, Batch{ID: "b3", Kind: KindWithdraw, TargetBatch: "b1"})
	if err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	if len(groups) != 2 {
		t.Fatalf("expected groups A and B recomputed, got %v", groups)
	}
	av := st.Metrics["A"]
	last := av[len(av)-1]
	if last.TriggerBatch != "b3" {
		t.Fatalf("trigger batch = %q, want b3", last.TriggerBatch)
	}
	if last.Denominator != 1 || last.SampleCount != 1 {
		t.Fatalf("denominator not rebuilt: denom=%v n=%v", last.Denominator, last.SampleCount)
	}
	bv := st.Metrics["B"]
	if len(bv) != 2 || bv[1].Denominator != 0 || bv[1].SampleCount != 0 {
		t.Fatalf("group B should have empty denominator after withdrawal: %+v", bv)
	}
}

func TestMixedRevisionAndDeletionRejected(t *testing.T) {
	err := Validate(Batch{
		ID:        "b2",
		Kind:      KindLabelRevision,
		Relabels:  []Relabel{{ID: "a1", NewLabel: "neg"}},
		SampleIDs: []string{"a1"},
	})
	if err == nil {
		t.Fatal("mixed label revision + deletion batch must be rejected")
	}
}

func TestSequentialBatchesKeepOwnTrigger(t *testing.T) {
	st := state.New()
	w := testWeights()
	ingest(t, st, w, "b1",
		sample("a1", "A", "pos", "b1"), sample("a2", "A", "pos", "b1"))
	if _, err := Apply(st, w, Batch{ID: "b2", Kind: KindLabelRevision,
		Relabels: []Relabel{{ID: "a1", NewLabel: "neg"}}}); err != nil {
		t.Fatalf("relabel: %v", err)
	}
	if _, err := Apply(st, w, Batch{ID: "b3", Kind: KindDeletion, SampleIDs: []string{"a2"}}); err != nil {
		t.Fatalf("deletion: %v", err)
	}
	vs := st.Metrics["A"]
	if len(vs) != 3 {
		t.Fatalf("expected 3 versions, got %d", len(vs))
	}
	if vs[1].TriggerBatch != "b2" || vs[2].TriggerBatch != "b3" {
		t.Fatalf("trigger batches not preserved: %q %q", vs[1].TriggerBatch, vs[2].TriggerBatch)
	}
	if vs[1].Value != 0.5 || vs[2].Value != 0 {
		t.Fatalf("unexpected values: v2=%v v3=%v", vs[1].Value, vs[2].Value)
	}
	if vs[2].Denominator != 1 {
		t.Fatalf("stale denominator reused: %v", vs[2].Denominator)
	}
}

func TestDuplicateBatchRejected(t *testing.T) {
	st := state.New()
	w := testWeights()
	ingest(t, st, w, "b1", sample("a1", "A", "pos", "b1"))
	if _, err := Apply(st, w, Batch{ID: "b1", Kind: KindDeletion, SampleIDs: []string{"a1"}}); err == nil {
		t.Fatal("re-applying batch id b1 must fail")
	}
}
