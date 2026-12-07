package main

import (
	"fmt"
	"sort"

	"outlierreview/internal/domain"
	"outlierreview/internal/store"
)

func runReport(args []string) error {
	fs := parseFlags("report", args)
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

	fmt.Printf("state version=%d round=%d updatedAt=%s\n", state.Version, state.Round, state.UpdatedAt)
	fmt.Printf("records=%d pending candidates=%d confirmations=%d applied fixes=%d\n",
		len(state.Records), len(state.Candidates), len(state.Confirmations), len(state.AppliedFixes))

	if len(state.History) > 0 {
		last := state.History[len(state.History)-1]
		fmt.Println("\nlast round vs previous reopen:")
		printRound(last)
		if len(state.History) >= 2 {
			prev := state.History[len(state.History)-2]
			fmt.Println("\nprevious round:")
			printRound(prev)
		}
	}

	fields := make([]string, 0)
	seen := map[string]bool{}
	for _, rec := range state.Records {
		if !seen[rec.Field] {
			seen[rec.Field] = true
			fields = append(fields, rec.Field)
		}
	}
	sort.Strings(fields)
	fmt.Println("\nhistorical distribution basis:")
	for _, f := range fields {
		var snap domain.StatsSnapshot
		if len(state.History) > 0 {
			snap = state.History[len(state.History)-1].StatsByField[f]
		}
		fmt.Printf("  %s: n=%d median=%.4g mad=%.4g q1=%.4g q3=%.4g iqr=%.4g smallN=%v\n",
			f, snap.N, snap.Median, snap.MAD, snap.Q1, snap.Q3, snap.IQR, snap.SmallN)
	}
	return nil
}

func printRound(r domain.RoundReport) {
	fmt.Printf("  round=%d records=%d at=%s\n", r.Round, r.TotalRecords, r.At)
	fmt.Printf("  new=%v carried=%v reopened=%v confirmed-skipped=%v\n",
		r.NewCandidates, r.CarriedCandidates, r.Reopened, r.ConfirmedSkipped)
}
