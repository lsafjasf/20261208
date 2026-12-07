package main

import (
	"fmt"

	"outlierreview/internal/batchfix"
	"outlierreview/internal/store"
)

func runBatchFix(args []string) error {
	fs := parseFlags("batch-fix", args)
	stateDir := fs.String("state", "", "state directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *stateDir == "" {
		return fmt.Errorf("--state is required")
	}

	st := store.New(*stateDir)
	state, err := st.Load()
	if err != nil {
		return err
	}

	outcomes := batchfix.Run(state, state.Round+1, nowUTC())
	if err := st.Save(state); err != nil {
		return err
	}

	fixed, skipped, unresolved := 0, 0, 0
	for _, o := range outcomes {
		switch o.Action {
		case batchfix.ActionFixed:
			fixed++
		case batchfix.ActionSkipped:
			skipped++
		default:
			unresolved++
		}
		fmt.Printf("%s: %s %s\n", o.RecordID, o.Action, o.Detail)
	}
	fmt.Printf("batch complete: %d fixed, %d confirmed-skipped, %d left for human review\n",
		fixed, skipped, unresolved)
	return nil
}
