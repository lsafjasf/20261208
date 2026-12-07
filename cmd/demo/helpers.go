package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"blockimpute/impute"
	"blockimpute/ledger"
	"blockimpute/render"
	"blockimpute/review"
	"blockimpute/series"
	"blockimpute/store"
)

// runMethod computes candidate estimates for every missing block with one
// method generation, stores them as a new separated ledger version and
// accepts the whole table.
func runMethod(
	l *ledger.Ledger,
	samples []series.Sample,
	points []series.Point,
	m impute.Method,
	dataDir, wantVersionID string,
	noteAt time.Time,
	note string,
) error {
	pattern := series.DetectBlocks(series.MockMetricID, samples, noteAt)
	var estimates []impute.Estimate
	for _, block := range pattern.Blocks {
		rows, err := m.Estimate(series.MockMetricID, samples, block, noteAt)
		if err != nil {
			return err
		}
		estimates = append(estimates, rows...)
	}
	version, err := l.AddVersion(m, estimates, noteAt)
	if err != nil {
		return err
	}
	if version.VersionID != wantVersionID {
		return fmt.Errorf("demo: expected %s, got %s", wantVersionID, version.VersionID)
	}
	if _, err := l.AcceptAll(version.VersionID, note, noteAt); err != nil {
		return err
	}
	render.EstimateTable(os.Stdout, version.VersionID, version.Method, version.MethodVer, version.Estimates)
	return nil
}

// demonstrateRollback restores the checkpointed state, snapshots it, then
// re-applies the same backfill so the final on-disk state includes both the
// rollback trail and the upstream-corrected series.
func demonstrateRollback(
	l *ledger.Ledger,
	cp ledger.Checkpoint,
	filledFinal []series.Point,
	backfills []review.Backfill,
	dataDir string,
	at func(int) time.Time,
) error {
	restored, err := l.Rollback(cp, at(45))
	if err != nil {
		return err
	}
	if err := store.WriteJSON(filepath.Join(dataDir, "series", "rolled-back-checkpoint.json"), restored); err != nil {
		return err
	}
	fmt.Println("== Rollback restored checkpoint cp-pre-backfill ==")
	render.SeriesTable(os.Stdout, restored)

	report2, reFilled, err := review.ApplyBackfill(
		l, restored, backfills, cp.ID,
		filepath.Join(dataDir, "reviews", "backfill-002-reapplied.json"),
		series.MockMetricID, at(55),
	)
	if err != nil {
		return err
	}
	if err := store.WriteJSON(filepath.Join(dataDir, "series", "final-after-backfill.json"), reFilled); err != nil {
		return err
	}
	fmt.Println("== Backfill re-applied after rollback; metrics re-evaluated ==")
	render.MetricTable(os.Stdout, report2.Before, report2.After)
	return nil
}
