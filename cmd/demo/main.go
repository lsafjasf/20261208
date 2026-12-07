// Command demo runs the full block-missingness imputation workflow against the
// local mock feed and persists every artifact as JSON under the data dir:
// missing pattern, method catalog, per-version estimate tables, acceptances,
// rollback checkpoints, filled series snapshots and backfill review reports.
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

type methodInfo struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "demo failed:", err)
		os.Exit(1)
	}
}

func run() error {
	dataDir := "data"
	clock := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	at := func(minutes int) time.Time { return clock.Add(time.Duration(minutes) * time.Minute) }

	samples := series.MockSamples()
	pattern := series.DetectBlocks(series.MockMetricID, samples, at(0))
	if err := store.WriteJSON(filepath.Join(dataDir, "missing_pattern.json"), pattern); err != nil {
		return err
	}
	fmt.Println("== Missing pattern (data/missing_pattern.json) ==")
	render.PatternTable(os.Stdout, pattern)

	methods := []methodInfo{
		{Name: "block_mean", Version: "v1", Description: "global observed mean applied to every missing position"},
		{Name: "linear_interpolation", Version: "v2", Description: "interpolation between observed block neighbors; mean fallback at edges"},
	}
	if err := store.WriteJSON(filepath.Join(dataDir, "methods.json"), methods); err != nil {
		return err
	}

	points := series.BuildPoints(samples)
	l, err := ledger.OpenOrInit(filepath.Join(dataDir, "ledger"), series.MockMetricID)
	if err != nil {
		return err
	}

	if err := runMethod(l, samples, points, impute.BlockMean{}, dataDir, "ledger-v1", at(5), "initial fill with block mean v1"); err != nil {
		return err
	}
	filledV1 := l.FilledPoints(points)
	if err := store.WriteJSON(filepath.Join(dataDir, "series", "filled-ledger-v1.json"), filledV1); err != nil {
		return err
	}

	fmt.Println("== Filled series after v1 acceptance ==")
	render.SeriesTable(os.Stdout, filledV1)

	if err := runMethod(l, samples, points, impute.LinearInterpolation{}, dataDir, "ledger-v2", at(15), "method upgrade: linear interpolation v2"); err != nil {
		return err
	}
	filledV2 := l.FilledPoints(points)
	if err := store.WriteJSON(filepath.Join(dataDir, "series", "filled-ledger-v2.json"), filledV2); err != nil {
		return err
	}

	fmt.Println("== Filled series after v2 upgrade (v1 table kept, marked superseded) ==")
	render.SeriesTable(os.Stdout, filledV2)

	cp, err := l.SaveCheckpoint("cp-pre-backfill", "before upstream backfill", filledV2, at(25))
	if err != nil {
		return err
	}
	fmt.Printf("== Rollback checkpoint saved: %s ==\n\n", filepath.Join(l.CheckpointsDir(), cp.ID+".json"))

	backfills := []review.Backfill{
		{Position: 3, Timestamp: samples[3].Timestamp, Value: 15, Source: "upstream-feed/2026-12-08"},
		{Position: 4, Timestamp: samples[4].Timestamp, Value: 17, Source: "upstream-feed/2026-12-08"},
	}
	report1, filledFinal, err := review.ApplyBackfill(
		l, filledV2, backfills, cp.ID,
		filepath.Join(dataDir, "reviews", "backfill-001.json"),
		series.MockMetricID, at(35),
	)
	if err != nil {
		return err
	}
	fmt.Println("== Upstream backfill applied; metrics re-evaluated ==")
	render.MetricTable(os.Stdout, report1.Before, report1.After)
	render.SeriesTable(os.Stdout, filledFinal)

	if err := demonstrateRollback(l, cp, filledFinal, backfills, dataDir, at); err != nil {
		return err
	}

	fmt.Println("== Acceptance records (data/ledger/acceptances.json) ==")
	for _, rec := range l.Acceptances() {
		fmt.Printf("%s %s %s/%s position=%d at=%s note=%q\n",
			rec.EstimateID, rec.Decision, rec.Method, rec.MethodVer,
			rec.Position, rec.AcceptedAt.Format("15:04"), rec.Note)
	}
	return nil
}
