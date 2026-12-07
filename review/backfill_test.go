package review

import (
	"path/filepath"
	"testing"
	"time"

	"blockimpute/impute"
	"blockimpute/ledger"
	"blockimpute/series"
	"blockimpute/store"
)

func setupLedger(t *testing.T) (*ledger.Ledger, []series.Point, time.Time) {
	t.Helper()
	dir := t.TempDir()
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	samples := series.MockSamples()
	points := series.BuildPoints(samples)
	pattern := series.DetectBlocks(series.MockMetricID, samples, at)

	l, err := ledger.OpenOrInit(dir, series.MockMetricID)
	if err != nil {
		t.Fatal(err)
	}
	var estimates []impute.Estimate
	for _, block := range pattern.Blocks {
		rows, err := impute.LinearInterpolation{}.Estimate(series.MockMetricID, samples, block, at)
		if err != nil {
			t.Fatal(err)
		}
		estimates = append(estimates, rows...)
	}
	v, err := l.AddVersion(impute.LinearInterpolation{}, estimates, at)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.AcceptAll(v.VersionID, "fill", at); err != nil {
		t.Fatal(err)
	}
	return l, l.FilledPoints(points), at
}

func TestApplyBackfillSupersedesAndReevaluates(t *testing.T) {
	l, filled, at := setupLedger(t)
	cp, err := l.SaveCheckpoint("cp", "pre-backfill", filled, at.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	samples := series.MockSamples()
	backfills := []Backfill{{Position: 3, Timestamp: samples[3].Timestamp, Value: 15, Source: "feed"}}
	reportPath := filepath.Join(t.TempDir(), "review.json")

	report, updated, err := ApplyBackfill(l, filled, backfills, cp.ID, reportPath, series.MockMetricID, at.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if updated[3].Provenance != series.ProvenanceObserved || updated[3].Value != 15 || updated[3].EstimateID != "" {
		t.Fatalf("backfilled slot must become observed: %+v", updated[3])
	}
	if report.After.ObservedCount != report.Before.ObservedCount+1 {
		t.Fatalf("observed count must rise by one: before=%d after=%d",
			report.Before.ObservedCount, report.After.ObservedCount)
	}
	if len(report.SupersededEstimates) != 1 {
		t.Fatalf("one estimate should be superseded, got %v", report.SupersededEstimates)
	}

	var reloaded Report
	if err := store.ReadJSON(reportPath, &reloaded); err != nil {
		t.Fatalf("review report not persisted: %v", err)
	}
	if reloaded.CheckpointID != "cp" {
		t.Fatalf("report must reference rollback position, got %q", reloaded.CheckpointID)
	}
}

func TestApplyBackfillRejectsObservedSlot(t *testing.T) {
	l, filled, at := setupLedger(t)
	cp, _ := l.SaveCheckpoint("cp", "pre", filled, at)
	backfills := []Backfill{{Position: 0, Timestamp: time.Now(), Value: 99, Source: "feed"}}
	_, _, err := ApplyBackfill(l, filled, backfills, cp.ID,
		filepath.Join(t.TempDir(), "r.json"), series.MockMetricID, at)
	if err == nil {
		t.Fatal("backfilling an observed slot must be rejected")
	}
}

func TestEvaluateCountsProvenanceSeparately(t *testing.T) {
	snap := Evaluate(series.BuildPoints(series.MockSamples()))
	if snap.ObservedCount != 8 || snap.EstimatedCount != 4 {
		t.Fatalf("provenance counts wrong: %+v", snap)
	}
}
