package ledger

import (
	"path/filepath"
	"testing"
	"time"

	"blockimpute/impute"
	"blockimpute/series"
	"blockimpute/store"
)

func buildEstimates(t *testing.T, m impute.Method) []impute.Estimate {
	t.Helper()
	at := time.Now()
	samples := series.MockSamples()
	pattern := series.DetectBlocks(series.MockMetricID, samples, at)
	var estimates []impute.Estimate
	for _, block := range pattern.Blocks {
		rows, err := m.Estimate(series.MockMetricID, samples, block, at)
		if err != nil {
			t.Fatal(err)
		}
		estimates = append(estimates, rows...)
	}
	return estimates
}

func TestVersionsStaySeparatedAndOldMethodTagged(t *testing.T) {
	dir := t.TempDir()
	l, err := OpenOrInit(dir, series.MockMetricID)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

	v1, err := l.AddVersion(impute.BlockMean{}, buildEstimates(t, impute.BlockMean{}), at)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.AcceptAll(v1.VersionID, "first fill", at); err != nil {
		t.Fatal(err)
	}

	v2, err := l.AddVersion(impute.LinearInterpolation{}, buildEstimates(t, impute.LinearInterpolation{}), at.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if v2.VersionID != "ledger-v2" || v2.Supersedes != "ledger-v1" {
		t.Fatalf("unexpected v2 metadata: %+v", v2)
	}

	// v1 table still exists on disk as its own file with its method labels.
	var reloaded Version
	if err := store.ReadJSON(filepath.Join(dir, "estimates", "ledger-v1.json"), &reloaded); err != nil {
		t.Fatal(err)
	}
	if reloaded.Status != StatusSuperseded || reloaded.Method != "block_mean" || reloaded.MethodVer != "v1" {
		t.Fatalf("v1 identity not preserved: %+v", reloaded)
	}
	for _, e := range reloaded.Estimates {
		if e.Method != "block_mean" || e.Status != impute.StatusSuperseded {
			t.Fatalf("v1 estimate lost method/status: %+v", e)
		}
	}

	// v2 rows never merge into v1.
	if len(v1.Estimates) != len(v2.Estimates) {
		t.Fatalf("both versions should cover the same 4 missing slots")
	}
	if l.ActiveVersion().VersionID != "ledger-v2" {
		t.Fatal("v2 must be active")
	}

	// Reopening the ledger reconstructs the index from JSON files.
	reopened, err := OpenOrInit(dir, series.MockMetricID)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.VersionOrder(); len(got) != 2 || got[0] != "ledger-v1" || got[1] != "ledger-v2" {
		t.Fatalf("bad version order after reload: %v", got)
	}
	if len(reopened.Acceptances()) != 4 {
		t.Fatalf("four v1 acceptances should persist, got %d", len(reopened.Acceptances()))
	}
}

func TestCheckpointRollbackRestoresState(t *testing.T) {
	dir := t.TempDir()
	l, err := OpenOrInit(dir, series.MockMetricID)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	points := series.BuildPoints(series.MockSamples())

	v1, _ := l.AddVersion(impute.BlockMean{}, buildEstimates(t, impute.BlockMean{}), at)
	l.AcceptAll(v1.VersionID, "v1", at)
	filledV1 := l.FilledPoints(points)

	cp, err := l.SaveCheckpoint("cp1", "pre-upgrade", filledV1, at)
	if err != nil {
		t.Fatal(err)
	}

	v2, _ := l.AddVersion(impute.LinearInterpolation{}, buildEstimates(t, impute.LinearInterpolation{}), at.Add(time.Minute))
	l.AcceptAll(v2.VersionID, "v2", at.Add(time.Minute))

	restored, err := l.Rollback(cp, at.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if l.ActiveVersion().VersionID != "ledger-v1" {
		t.Fatalf("rollback should restore v1 as active, got %s", l.ActiveVersion().VersionID)
	}
	for i, p := range restored {
		if p.Provenance != filledV1[i].Provenance || p.EstimateID != filledV1[i].EstimateID {
			t.Fatalf("restored points diverge at %d", i)
		}
	}

	loaded, err := l.LoadCheckpoint("cp1")
	if err != nil || loaded.ActiveVersion != "ledger-v1" {
		t.Fatalf("checkpoint not persisted correctly: %+v err=%v", loaded, err)
	}
}
