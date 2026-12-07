package main

import (
	"fmt"

	"attribution/internal/mockdata"
	"attribution/internal/service"
)

func runDemo(args []string) error {
	fs := newFlagSet("demo")
	dataDir := fs.String("data-dir", mockdata.DataDir, "artifact data directory")
	reportPath := fs.String("report", mockdata.ReportPath, "aggregated report JSON path")
	nowFlag := fs.String("now", "", "scenario clock (RFC3339); defaults to the fixed demo clock")
	if err := fs.Parse(args); err != nil {
		return err
	}

	now := mockdata.ScenarioNow
	if *nowFlag != "" {
		t, err := parseNow(*nowFlag)
		if err != nil {
			return err
		}
		now = t
	}

	result, err := service.RunDemo(*dataDir, *reportPath, now)
	if err != nil {
		return err
	}
	c := result.Report.Counts
	fmt.Printf("demo complete: data=%s report=%s\n", *dataDir, *reportPath)
	fmt.Printf("counts: batches=%d deliveries=%d records=%d snapshots=%d runs=%d confirmations=%d cases=%d confirmed=%d pending=%d\n",
		c.Batches, c.Deliveries, c.Records, c.Snapshots, c.Runs, c.Confirmations, c.Cases,
		c.ConfirmedCases, c.PendingReviewCases)
	for _, d := range result.Deliveries {
		fmt.Printf("  delivery #%d %s %s: sent=%d accepted=%d duplicate=%d\n",
			d.DeliverySeq, d.BatchID, d.Kind, d.SentRecords, d.AcceptedRecords, d.DuplicateRecords)
	}
	for _, cs := range result.Report.Cases {
		fmt.Printf("  case %s [%s] fixed=%s seq=%d\n",
			cs.Case.CaseID, cs.Case.Status, cs.Case.FixedCause, cs.Case.FixedExplanationSeq)
	}
	return nil
}
