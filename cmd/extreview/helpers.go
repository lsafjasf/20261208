package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"outlierreview/internal/domain"
	"outlierreview/internal/mockdata"
	"outlierreview/internal/store"
)

func parseFlags(name string, args []string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	return fs
}

func loadOrInit(st *store.Store) (*domain.State, error) {
	state, err := st.Load()
	if err == store.ErrNotFound {
		return domain.NewState(), nil
	}
	if err != nil {
		return nil, err
	}
	return state, nil
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func runMock(args []string) error {
	fs := parseFlags("mock", args)
	out := fs.String("out", "", "output JSON file")
	variant := fs.String("variant", "r1", "r1 (boundary cases) or r2 (changed evidence)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	var ds mockdata.InputFile
	switch *variant {
	case "r1":
		ds = mockdata.Dataset()
	case "r2":
		ds = mockdata.DatasetWithChangedEvidence()
	default:
		return fmt.Errorf("unknown mock variant %q", *variant)
	}

	data, err := marshalIndent(ds)
	if err != nil {
		return err
	}
	if *out == "" {
		_, err := os.Stdout.Write(data)
		return err
	}
	return os.WriteFile(*out, data, 0o644)
}
