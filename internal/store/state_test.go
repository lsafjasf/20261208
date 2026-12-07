package store

import (
	"path/filepath"
	"testing"

	"summaryrank/internal/model"
)

func TestFreezeAndRollback(t *testing.T) {
	dir := t.TempDir()
	st := &State{}
	snap := model.Snapshot{
		SchemaVersion: "summaryrank.snapshot/v1",
		RoundID:       "r1",
		FrozenAt:      "t1",
		Metrics:       []model.Metric{{ID: "m1", Baseline: 1, Value: 2, SampleSize: 1000, Evidence: model.Evidence{Version: 2, Status: "verified"}}},
	}
	rec, err := st.Freeze(dir, snap)
	if err != nil {
		t.Fatalf("freeze: %v", err)
	}
	if st.CurrentRoundID != "r1" || rec.InputCanonicalSha256 == "" {
		t.Fatalf("unexpected record %+v", rec)
	}

	snap2 := snap
	snap2.RoundID = "r2"
	snap2.FrozenAt = "t2"
	if _, err := st.Freeze(dir, snap2); err != nil {
		t.Fatalf("freeze r2: %v", err)
	}
	if st.CurrentRoundID != "r2" {
		t.Fatalf("current = %s, want r2", st.CurrentRoundID)
	}

	got, err := st.LoadSnapshot(dir, "r1")
	if err != nil {
		t.Fatalf("load snapshot: %v", err)
	}
	if got.RoundID != "r1" || len(got.Metrics) != 1 || got.InputCanonicalSha256 != rec.InputCanonicalSha256 {
		t.Fatalf("snapshot mismatch: %+v", got)
	}

	if _, err := st.Rollback("r1", "t3"); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if st.CurrentRoundID != "r1" {
		t.Fatalf("after rollback current = %s, want r1", st.CurrentRoundID)
	}
	last := st.Events[len(st.Events)-1]
	if last.Type != "rollback" {
		t.Fatalf("last event = %+v", last)
	}

	// 状态台账可落盘并重新加载。
	statePath := filepath.Join(dir, "state.json")
	if err := st.Save(statePath); err != nil {
		t.Fatalf("save: %v", err)
	}
	reloaded, err := LoadState(statePath)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.CurrentRoundID != "r1" || len(reloaded.Rounds) != 2 {
		t.Fatalf("reloaded state mismatch: %+v", reloaded)
	}
}

func TestHashStableAndShort(t *testing.T) {
	h1, _ := HashJSON(map[string]int{"a": 1, "b": 2})
	h2, _ := HashJSON(map[string]int{"b": 2, "a": 1})
	if h1 != h2 {
		t.Fatal("canonical hash must be order-independent for maps")
	}
	if Short(h1) != h1[:12] {
		t.Fatal("short fingerprint mismatch")
	}
}
