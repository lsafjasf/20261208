package main

import (
	"path/filepath"
	"testing"

	"blockimpute/ledger"
	"blockimpute/series"
	"blockimpute/store"
)

func TestRunProducesVersionedArtifacts(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := run(); err != nil {
		t.Fatal(err)
	}

	required := []string{
		filepath.Join("data", "missing_pattern.json"),
		filepath.Join("data", "methods.json"),
		filepath.Join("data", "ledger", "index.json"),
		filepath.Join("data", "ledger", "acceptances.json"),
		filepath.Join("data", "ledger", "estimates", "ledger-v1.json"),
		filepath.Join("data", "ledger", "estimates", "ledger-v2.json"),
		filepath.Join("data", "ledger", "checkpoints", "cp-pre-backfill.json"),
		filepath.Join("data", "reviews", "backfill-001.json"),
		filepath.Join("data", "reviews", "backfill-002-reapplied.json"),
		filepath.Join("data", "series", "filled-ledger-v1.json"),
		filepath.Join("data", "series", "filled-ledger-v2.json"),
		filepath.Join("data", "series", "rolled-back-checkpoint.json"),
		filepath.Join("data", "series", "final-after-backfill.json"),
	}
	for _, path := range required {
		if err := store.ReadJSON(path, new(any)); err != nil {
			t.Fatalf("artifact %s missing or invalid JSON: %v", path, err)
		}
	}

	var v1, v2 ledger.Version
	if err := store.ReadJSON(filepath.Join("data", "ledger", "estimates", "ledger-v1.json"), &v1); err != nil {
		t.Fatal(err)
	}
	if err := store.ReadJSON(filepath.Join("data", "ledger", "estimates", "ledger-v2.json"), &v2); err != nil {
		t.Fatal(err)
	}
	if v1.Method != "block_mean" || v1.MethodVer != "v1" || v1.Status != ledger.StatusSuperseded {
		t.Fatalf("v1 table must retain its method and be marked superseded: %+v", v1)
	}
	if v2.Method != "linear_interpolation" || v2.MethodVer != "v2" || v2.Status != ledger.StatusActive {
		t.Fatalf("v2 table must be the active upgrade: %+v", v2)
	}
	if len(v1.Estimates) != 4 || len(v2.Estimates) != 4 {
		t.Fatalf("each version must hold its own 4 rows, got %d/%d", len(v1.Estimates), len(v2.Estimates))
	}

	var final []series.Point
	if err := store.ReadJSON(filepath.Join("data", "series", "final-after-backfill.json"), &final); err != nil {
		t.Fatal(err)
	}
	if final[3].Provenance != series.ProvenanceObserved || final[3].Value != 15 {
		t.Fatalf("backfilled slot must be observed 15 in final series: %+v", final[3])
	}
	if final[5].Provenance != series.ProvenanceObserved || final[5].Value != 20 {
		t.Fatalf("untouched observed slot changed: %+v", final[5])
	}
	var observed, estimated int
	for _, p := range final {
		switch p.Provenance {
		case series.ProvenanceObserved:
			observed++
		case series.ProvenanceEstimated:
			estimated++
		}
	}
	if observed != 10 || estimated != 2 {
		t.Fatalf("final provenance counts wrong: observed=%d estimated=%d", observed, estimated)
	}
}
