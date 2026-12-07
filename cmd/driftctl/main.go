// Command driftctl cross-checks samples against weighting rules, applies
// trigger batches sequentially, and reports group metrics with drift
// intervals. All state, rules and batches live in JSON files.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"

	"driftctl/internal/drift"
	"driftctl/internal/engine"
	"driftctl/internal/mock"
	"driftctl/internal/state"
	"driftctl/internal/weights"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "mock":
		err = cmdMock(os.Args[2:])
	case "ingest":
		err = cmdIngest(os.Args[2:])
	case "apply":
		err = cmdApply(os.Args[2:])
	case "report":
		err = cmdReport(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  driftctl mock   -conf mock.json -out samples.json
  driftctl ingest -store store.json -weights weights.json -samples samples.json
  driftctl apply  -store store.json -weights weights.json -batch batch.json
  driftctl report -store store.json`)
}

func cmdMock(args []string) error {
	fs := flag.NewFlagSet("mock", flag.ContinueOnError)
	conf := fs.String("conf", "", "mock config JSON")
	out := fs.String("out", "", "output samples JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c, err := mock.LoadConfig(*conf)
	if err != nil {
		return err
	}
	samples, err := mock.Generate(c)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(samples, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, append(data, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("mock: wrote %d samples (batch %s) to %s\n", len(samples), c.Batch, *out)
	return nil
}

func cmdIngest(args []string) error {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	storePath := fs.String("store", "", "store JSON")
	weightsPath := fs.String("weights", "", "weights JSON")
	samplesPath := fs.String("samples", "", "samples JSON")
	batchID := fs.String("batch", "", "batch id (default: samples file batch field)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	w, err := weights.Load(*weightsPath)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(*samplesPath)
	if err != nil {
		return fmt.Errorf("read samples: %w", err)
	}
	var samples []state.Sample
	if err := json.Unmarshal(data, &samples); err != nil {
		return fmt.Errorf("parse samples %s: %w", *samplesPath, err)
	}
	if issues := w.Check(samples); len(issues) > 0 {
		for _, is := range issues {
			fmt.Fprintln(os.Stderr, "cross-check:", is)
		}
		return fmt.Errorf("cross-check failed with %d issue(s)", len(issues))
	}
	id := *batchID
	if id == "" && len(samples) > 0 {
		id = samples[0].Batch
	}
	st, err := state.Load(*storePath)
	if err != nil {
		return err
	}
	groups, err := engine.Apply(st, w, engine.Batch{ID: id, Kind: engine.KindIngest, Samples: samples})
	if err != nil {
		return err
	}
	if err := st.Save(*storePath); err != nil {
		return err
	}
	fmt.Printf("ingest: batch %s applied, recomputed groups %v\n", id, groups)
	return nil
}

func cmdApply(args []string) error {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	storePath := fs.String("store", "", "store JSON")
	weightsPath := fs.String("weights", "", "weights JSON")
	batchPath := fs.String("batch", "", "batch JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	w, err := weights.Load(*weightsPath)
	if err != nil {
		return err
	}
	b, err := engine.LoadBatch(*batchPath)
	if err != nil {
		return err
	}
	st, err := state.Load(*storePath)
	if err != nil {
		return err
	}
	groups, err := engine.Apply(st, w, b)
	if err != nil {
		return err
	}
	if err := st.Save(*storePath); err != nil {
		return err
	}
	fmt.Printf("apply: batch %s (%s) applied, recomputed groups %v\n", b.ID, b.Kind, groups)
	return nil
}

func cmdReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	storePath := fs.String("store", "", "store JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := state.Load(*storePath)
	if err != nil {
		return err
	}
	curr := drift.Proportions(st.ActiveSamples())
	iv := drift.Locate(st.Baseline, st.Batches, curr)
	fmt.Printf("baseline: %s\n", formatShares(st.Baseline))
	fmt.Printf("current:  %s\n", formatShares(curr))
	fmt.Printf("drift: PSI=%.4f severity=%s", iv.CurrentPSI, iv.Severity)
	if iv.OnsetBatch != "" {
		fmt.Printf(" interval=[%s(seq %d) .. now]", iv.OnsetBatch, iv.OnsetSeq)
	}
	fmt.Println()
	groups := make([]string, 0, len(st.Metrics))
	for g := range st.Metrics {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	for _, g := range groups {
		fmt.Printf("group %s:\n", g)
		for _, v := range st.Metrics[g] {
			mark := "comparable"
			if !v.Comparable {
				mark = "NOT-comparable"
			}
			fmt.Printf("  v%-3d value=%.4f denom=%.4f n=%-5d trigger=%-8s %s\n",
				v.Seq, v.Value, v.Denominator, v.SampleCount, v.TriggerBatch, mark)
		}
	}
	return nil
}

func formatShares(shares map[string]float64) string {
	keys := make([]string, 0, len(shares))
	for k := range shares {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := ""
	for i, k := range keys {
		if i > 0 {
			out += " "
		}
		out += fmt.Sprintf("%s=%.3f", k, shares[k])
	}
	return out
}
