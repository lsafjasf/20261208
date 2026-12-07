package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"faultrca/internal/domain"
	"faultrca/internal/engine"
	"faultrca/internal/replay"
	"faultrca/internal/store"
)

// runDemo executes a deterministic four-round scenario that exercises every
// persistence rule: aggregation, exclusion retention, re-inclusion on new
// evidence, low-sample flags, mock replay, backfills and immutable repairs.
func runDemo(rest []string) error {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	stateDir := fs.String("state", "state-demo", "directory for demo JSON files")
	if err := fs.Parse(rest); err != nil {
		return err
	}
	if err := os.RemoveAll(*stateDir); err != nil {
		return err
	}

	st, err := store.New(*stateDir)
	if err != nil {
		return err
	}
	defer st.Close()

	base := time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)
	eng := engine.New(st, replay.NewMock(), engine.Config{
		WindowSize:     time.Hour,
		LowSampleMin:   3,
		AnomalyMinHits: 5,
		Now:            base.Add(4 * time.Hour),
	})

	fmt.Println("== Round 1: device/batch/shift co-varying faults ==")
	round1 := buildRound1(base)
	rep1, err := eng.RunRound(round1)
	if err != nil {
		return err
	}
	printReport(rep1)

	fmt.Println("\n== Completed repair is recorded (immutable) ==")
	repair := domain.RepairRecord{
		ID:          "R-1001",
		DeviceID:    "DEV-A",
		BatchID:     "B1",
		Shift:       "S1",
		FaultCode:   "F42",
		Action:      "replaced spindle bearing",
		CompletedAt: base.Add(75 * time.Minute),
		RecordedAt:  base.Add(90 * time.Minute),
	}
	if err := eng.AddRepair(repair); err != nil {
		return err
	}
	fmt.Println("repair", repair.ID, "stored; later rounds must not rewrite it")

	fmt.Println("\n== Round 2: analyst rules out the leading hypothesis ==")
	eng.SetNow(base.Add(3 * time.Hour))
	exc, err := eng.Exclude(domain.CandidateKey{
		DeviceID: "DEV-A", BatchID: "B1", Shift: "S1", FaultCode: "F42",
	}, "bearing confirmed healthy by manual inspection", "analyst.li")
	if err != nil {
		return err
	}
	fmt.Println("exclusion retained:", exc.ID, "-", exc.Reason)
	rep2, err := eng.RunRound(nil)
	if err != nil {
		return err
	}
	printReport(rep2)

	fmt.Println("\n== Round 3: new evidence re-includes the excluded combination ==")
	eng.SetNow(base.Add(5 * time.Hour))
	round3 := buildRound3(base)
	rep3, err := eng.RunRound(round3)
	if err != nil {
		return err
	}
	printReport(rep3)

	fmt.Println("\n== Round 4: anomalous batch B6 triggers local mock replay ==")
	eng.SetNow(base.Add(8 * time.Hour))
	round4 := buildRound4(base)
	rep4, err := eng.RunRound(round4)
	if err != nil {
		return err
	}
	printReport(rep4)

	fmt.Println("\n== Final persisted state ==")
	snap, err := eng.Snapshot()
	if err != nil {
		return err
	}
	printSnapshot(snap)
	verifyRepairUntouched(snap, repair)
	return nil
}

func buildRound1(base time.Time) []domain.LogRecord {
	var recs []domain.LogRecord
	mk := func(id string, minute int, device, batch, shift, code string, sev domain.Severity) {
		recs = append(recs, domain.LogRecord{
			ID: id, OccurredAt: base.Add(time.Duration(minute) * time.Minute),
			DeviceID: device, BatchID: batch, Shift: shift,
			FaultCode: code, Severity: sev, Source: "line",
		})
	}
	// Strong recurring signal across two windows.
	for i, m := range []int{5, 20, 40, 65, 80} {
		sev := domain.SeverityWarning
		if i == 4 {
			sev = domain.SeverityCritical
		}
		mk(fmt.Sprintf("L-%02d", i), m, "DEV-A", "B1", "S1", "F42", sev)
	}
	// Secondary, smaller combination in one window.
	mk("L-05", 10, "DEV-B", "B2", "S2", "F42", domain.SeverityWarning)
	mk("L-06", 30, "DEV-B", "B2", "S2", "F42", domain.SeverityWarning)
	mk("L-07", 50, "DEV-B", "B2", "S2", "F42", domain.SeverityCritical)
	// Low-sample combination.
	mk("L-08", 15, "DEV-C", "B3", "S1", "F77", domain.SeverityInfo)
	return recs
}

func buildRound3(base time.Time) []domain.LogRecord {
	return []domain.LogRecord{
		{
			ID: "L-09", OccurredAt: base.Add(130 * time.Minute),
			DeviceID: "DEV-A", BatchID: "B1", Shift: "S1",
			FaultCode: "F42", Severity: domain.SeverityCritical, Source: "line",
		},
		{
			ID: "L-10", OccurredAt: base.Add(145 * time.Minute),
			DeviceID: "DEV-A", BatchID: "B1", Shift: "S1",
			FaultCode: "F42", Severity: domain.SeverityCritical, Source: "line",
		},
		// Late-arriving record whose event time predates round-1 data:
		// it must be stored as a backfill.
		{
			ID: "L-11", OccurredAt: base.Add(3 * time.Minute),
			DeviceID: "DEV-B", BatchID: "B2", Shift: "S2",
			FaultCode: "F42", Severity: domain.SeverityWarning, Source: "line",
		},
	}
}

func buildRound4(base time.Time) []domain.LogRecord {
	var recs []domain.LogRecord
	for i := 0; i < 11; i++ {
		recs = append(recs, domain.LogRecord{
			ID:         fmt.Sprintf("L-B6-%02d", i),
			OccurredAt: base.Add(time.Duration(150+i*3) * time.Minute),
			DeviceID:   "DEV-D",
			BatchID:    "B6",
			Shift:      "S3",
			FaultCode:  "F99",
			Severity:   domain.SeverityCritical,
			Source:     "line",
		})
	}
	return recs
}

func verifyRepairUntouched(snap *store.State, want domain.RepairRecord) {
	for _, rec := range snap.Repairs {
		if rec.ID == want.ID && rec == want {
			fmt.Println("\nimmutability check: repair", rec.ID, "unchanged across all rounds")
			return
		}
	}
	fmt.Println("\nWARNING: expected repair record was not preserved")
}

func printReport(rep *engine.Report) {
	fmt.Printf("round %d: %d candidates, %d hypothesis change(s), replay=[%v]\n",
		rep.Round, len(rep.Candidates), len(rep.Changes), joinBatches(rep.Replayed))
	for _, c := range rep.Candidates {
		fmt.Printf("  %-18s %s/%s/%s windows=%d count=%d score=%.3f backfill=%t\n",
			rep.Statuses[c.Key], c.Key.DeviceID, c.Key.BatchID, c.Key.Shift,
			len(c.Windows), c.Count, c.Score, c.Backfilled)
		if c.Excluded {
			fmt.Println("    excluded reason retained:", c.ExclusionReason)
		}
		if c.ReIncluded {
			fmt.Println("    re-included by new evidence; prior exclusion kept on file")
		}
	}
	for _, bf := range rep.Backfills {
		fmt.Printf("  backfill: %s origin=%s batch=%s record=%s\n",
			bf.ID, bf.Origin, bf.BatchID, bf.RecordID)
	}
}

func printSnapshot(snap *store.State) {
	fmt.Printf("rounds=%d logs=%d exclusions=%d backfills=%d repairs=%d replayBatches=%d\n",
		snap.Round, len(snap.Logs), len(snap.Exclusions),
		len(snap.Backfills), len(snap.Repairs), len(snap.ReplayedBatches))
	for _, exc := range snap.Exclusions {
		state := "active"
		if !exc.Active {
			state = "retained-inactive"
		}
		fmt.Printf("  exclusion %s [%s] %s: %s\n",
			exc.ID, state, exc.Key.DeviceID+"/"+exc.Key.FaultCode, exc.Reason)
	}
	for _, v := range snap.Versions {
		fmt.Printf("  version v%d at %s with %d candidates and %d changes\n",
			v.Version, v.CreatedAt.Format(time.RFC3339), len(v.Candidates), len(v.Changes))
	}
	raw, _ := json.MarshalIndent(snap.Repairs, "  ", "  ")
	fmt.Println("  repairs JSON:", string(raw))
}

func joinBatches(items []string) string {
	out := ""
	for i, b := range items {
		if i > 0 {
			out += ", "
		}
		out += b
	}
	return out
}
