package main

import (
	"fmt"
	"sort"

	"outlierreview/internal/domain"
	"outlierreview/internal/review"
	"outlierreview/internal/store"
)

func runList(args []string) error {
	fs := parseFlags("list", args)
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

	ids := make([]string, 0, len(state.Candidates))
	for id := range state.Candidates {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	if len(ids) == 0 {
		fmt.Println("no pending candidates")
		return nil
	}
	for _, id := range ids {
		c := state.Candidates[id]
		tag := ""
		if c.Requeued {
			tag = " [REQUEUED: evidence changed, prior reason preserved]"
		}
		fmt.Printf("%s field=%s value=%s reasons=%v%s\n", c.RecordID, c.Field, c.Value.Raw, c.Reasons, tag)
		fmt.Printf("    median=%.4g mad=%.4g iqr=[%.4g,%.4g] evidence=%s[%.4g,%.4g]\n",
			c.Stats.Median, c.Stats.MAD, c.Stats.Q1, c.Stats.Q3,
			c.Evidence.Source, c.Evidence.Min, c.Evidence.Max)
		if c.Suggested != nil {
			fmt.Printf("    suggested fix: %s\n", c.Suggested.Raw)
		}
	}
	return nil
}

func runReview(args []string) error {
	fs := parseFlags("review", args)
	stateDir := fs.String("state", "", "state directory")
	id := fs.String("id", "", "record id to confirm")
	decision := fs.String("decision", "", "keep | fix | defer")
	reason := fs.String("reason", "", "required human reason")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *stateDir == "" || *id == "" || *decision == "" || *reason == "" {
		return fmt.Errorf("--state, --id, --decision and --reason are required")
	}
	canonical := map[string]string{
		"keep":               domain.DecisionKeep,
		"fix":                domain.DecisionFix,
		"defer":              domain.DecisionDefer,
		domain.DecisionKeep:  domain.DecisionKeep,
		domain.DecisionFix:   domain.DecisionFix,
		domain.DecisionDefer: domain.DecisionDefer,
	}[*decision]
	if canonical == "" {
		return fmt.Errorf("decision must be one of %s, %s, %s",
			domain.DecisionKeep, domain.DecisionFix, domain.DecisionDefer)
	}

	st := store.New(*stateDir)
	state, err := st.Load()
	if err != nil {
		return err
	}

	conf, err := review.Confirm(state, *id, canonical, *reason, nowUTC())
	if err != nil {
		return err
	}
	if err := st.Save(state); err != nil {
		return err
	}
	fmt.Printf("confirmed %s: %s (%s)\n", conf.RecordID, conf.Decision, conf.Reason)
	return nil
}
