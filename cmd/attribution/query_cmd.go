package main

import (
	"fmt"
	"time"

	"attribution/internal/mockdata"
)

func runCompare(args []string) error {
	fs := newFlagSet("compare")
	dataDir := fs.String("data-dir", mockdata.DataDir, "artifact data directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	svc, _, err := openService(*dataDir)
	if err != nil {
		return err
	}
	defer svc.Close()
	bundles, err := svc.WriteComparisons()
	if err != nil {
		return err
	}
	for _, b := range bundles {
		fmt.Printf("comparison %s: before=%s after=%s pairs=%d\n",
			b.Case.CaseID, b.BeforeRun.RunID, b.AfterRun.RunID, len(b.ExplanationPairs))
	}
	return nil
}

func runReport(args []string) error {
	fs := newFlagSet("report")
	dataDir := fs.String("data-dir", mockdata.DataDir, "artifact data directory")
	out := fs.String("out", mockdata.ReportPath, "report JSON path")
	nowFlag := fs.String("now", "", "report clock RFC3339 (default: now)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	now, err := parseNow(*nowFlag)
	if err != nil {
		return err
	}
	svc, _, err := openService(*dataDir)
	if err != nil {
		return err
	}
	defer svc.Close()
	if err := svc.WriteReport(*out, *dataDir, now); err != nil {
		return err
	}
	r := svc.BuildReport(*dataDir, now)
	fmt.Printf("report written to %s: cases=%d confirmed=%d pending=%d runs=%d confirmations=%d\n",
		*out, r.Counts.Cases, r.Counts.ConfirmedCases, r.Counts.PendingReviewCases,
		r.Counts.Runs, r.Counts.Confirmations)
	return nil
}

func runList(args []string) error {
	fs := newFlagSet("list")
	dataDir := fs.String("data-dir", mockdata.DataDir, "artifact data directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	svc, st, err := openService(*dataDir)
	if err != nil {
		return err
	}
	defer svc.Close()

	fmt.Printf("data dir: %s (updated %s)\n", *dataDir, st.UpdatedAt.Format(time.RFC3339))
	fmt.Printf("batches=%d deliveries=%d records=%d snapshots=%d runs=%d confirmations=%d cases=%d\n",
		len(st.Batches), len(st.Deliveries), len(st.Records), len(st.Snapshots),
		len(st.Runs), len(st.Confirmations), len(st.Cases))
	for _, d := range st.Deliveries {
		fmt.Printf("  delivery #%d %s %s accepted=%d duplicate=%d at=%s\n",
			d.DeliverySeq, d.BatchID, d.Kind, d.AcceptedRecords, d.DuplicateRecords,
			d.DeliveredAt.Format(time.RFC3339))
	}
	for _, c := range st.Cases {
		fixed := c.FixedCause
		if fixed == "" {
			fixed = "-"
		}
		fmt.Printf("  case %-24s window=%s status=%-15s fixed=%-20s run=%s->%s confs=%v gaps=%d\n",
			c.CaseID, c.WindowID, c.Status, fixed, c.BeforeRunID, c.AfterRunID,
			c.ConfirmationIDs, len(c.Gaps))
	}
	for _, cf := range st.Confirmations {
		state := "ACCEPT"
		if !cf.Accepted {
			state = "REJECT"
		}
		reconf := ""
		if cf.Reconfirms != "" {
			reconf = " reconfirms=" + cf.Reconfirms
		}
		fmt.Printf("  conf %s %s %s cause=%s reviewer=%s%s\n",
			cf.ConfirmationID, state, cf.CaseID, cf.RequestedCause, cf.Reviewer, reconf)
	}
	return nil
}
