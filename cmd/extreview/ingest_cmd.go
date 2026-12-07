package main

import (
	"encoding/json"
	"fmt"
	"os"

	"outlierreview/internal/engine"
	"outlierreview/internal/mockdata"
	"outlierreview/internal/store"
)

func marshalIndent(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func runIngest(args []string) error {
	fs := parseFlags("ingest", args)
	stateDir := fs.String("state", "", "state directory")
	in := fs.String("in", "", "input JSON file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *stateDir == "" || *in == "" {
		return fmt.Errorf("--state and --in are required")
	}

	data, err := os.ReadFile(*in)
	if err != nil {
		return fmt.Errorf("read input: %w", err)
	}
	input, err := mockdata.Decode(data)
	if err != nil {
		return fmt.Errorf("parse input: %w", err)
	}

	st := store.New(*stateDir)
	state, err := loadOrInit(st)
	if err != nil {
		return err
	}

	report := engine.Ingest(state, input.Records, nowUTC())
	if err := st.Save(state); err != nil {
		return err
	}

	fmt.Printf("round %d ingested: %d records\n", report.Round, report.TotalRecords)
	fmt.Printf("  new candidates:      %v\n", report.NewCandidates)
	fmt.Printf("  carried candidates:  %v\n", report.CarriedCandidates)
	fmt.Printf("  reopened (evidence): %v\n", report.Reopened)
	fmt.Printf("  confirmed skipped:   %v\n", report.ConfirmedSkipped)
	fmt.Printf("  state: %s\n", st.Path())
	return nil
}
