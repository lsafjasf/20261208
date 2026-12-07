package main

import (
	"fmt"
	"sort"

	"attribution/internal/domain"
	"attribution/internal/mockdata"
	"attribution/internal/service"
)

func runExplain(args []string) error {
	fs := newFlagSet("explain")
	dataDir := fs.String("data-dir", mockdata.DataDir, "artifact data directory")
	window := fs.String("window", "", "single event window id (2006-01-02); default: every window with a snapshot")
	phase := fs.String("phase", domain.PhaseInitial, "run phase: initial|backfill")
	batchID := fs.String("batch", "CLI", "trigger batch id")
	nowFlag := fs.String("now", "", "run clock RFC3339 (default: now)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	now, err := parseNow(*nowFlag)
	if err != nil {
		return err
	}

	svc, st, err := openService(*dataDir)
	if err != nil {
		return err
	}
	defer svc.Close()

	windows := []string{*window}
	if *window == "" {
		seen := map[string]bool{}
		for _, sn := range st.Snapshots {
			if !seen[sn.WindowID] {
				seen[sn.WindowID] = true
				windows = append(windows, sn.WindowID)
			}
		}
		windows = windows[1:]
		sort.Strings(windows)
	}
	if len(windows) == 0 {
		return fmt.Errorf("no snapshots found in %s; run `attribution demo` or `attribution ingest` first", *dataDir)
	}

	for _, w := range windows {
		run, c, err := svc.ExplainWindow(service.ExplainOptions{
			WindowID: w, Metric: "gmv", Phase: *phase, TriggerBatchID: *batchID, At: now,
		})
		if err != nil {
			return err
		}
		caseStatus := "-"
		caseID := "-"
		if c != nil {
			caseStatus = c.Status
			caseID = c.CaseID
		}
		fmt.Printf("run %s window=%s phase=%s snapshot=%s observed=%g baseline=%g deviation=%.4f anomaly=%v primary=%s case=%s[%s]\n",
			run.RunID, run.WindowID, run.Phase, run.SnapshotID, run.Observed, run.Baseline,
			run.Deviation, run.Anomaly, run.PrimaryCause, caseID, caseStatus)
		for _, ex := range run.Explanations {
			fmt.Printf("  #%d %-20s %-9s conf=%.2f impact=%g src=%s evidence=%v\n",
				ex.Seq, ex.Cause, ex.Status, ex.Confidence, ex.Impact, ex.RequiredSource, ex.EvidenceIDs)
		}
	}
	return nil
}
