// Command attribution is the CLI for the late-data / caliber / business
// fluctuation attribution workflow. It is Go 1.24, standard library only.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "demo":
		err = runDemo(args)
	case "mock":
		err = runMock(args)
	case "ingest":
		err = runIngest(args)
	case "explain":
		err = runExplain(args)
	case "confirm":
		err = runConfirm(args)
	case "compare":
		err = runCompare(args)
	case "report":
		err = runReport(args)
	case "list":
		err = runList(args)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `attribution - event-time vs ingest-time anomaly attribution

Workflow:
  attribution demo [--data-dir artifacts/attribution] [--report artifacts/attribution_report.json]
      Rebuild the canonical three-case scenario and write all JSON evidence.
  attribution mock --kind late|initial [--out mock-late-batch.json]
      Write a replayable local mock batch (late batch is idempotent by RecordID).
  attribution ingest --data-dir DIR --in BATCH.json [--now RFC3339]
      Deliver one batch; dedupe records and recompute touched windows only.
  attribution explain --data-dir DIR [--window 2026-12-06] [--phase initial|backfill]
      [--batch BATCH_ID] [--now RFC3339]
      Build ordered explanations and upsert the case timeline.
  attribution confirm --data-dir DIR --case CASE_ID --cause CAUSE
      --evidence EV1,EV2 [--reviewer NAME] [--note TEXT] [--now RFC3339]
      Run the window+source gate and save the confirmation evidence chain.
  attribution compare --data-dir DIR
      Rewrite before/after side-by-side bundles for every case.
  attribution report --data-dir DIR [--out artifacts/attribution_report.json]
      Rewrite the aggregated report.
  attribution list --data-dir DIR
      Show cases, runs, confirmations and delivery counts.

Causes (fixed batch order): late_data, caliber_adjustment, business_fluctuation, unresolved.
`)
}
