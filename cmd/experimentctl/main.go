package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"experimentledger"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = runCommand(os.Args[2:])
	case "compare":
		err = compareCommand(os.Args[2:])
	case "reproduce":
		err = reproduceCommand(os.Args[2:])
	case "help", "-h", "--help":
		usage()
		return
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "experimentctl:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  experimentctl run       -manifest suite.json -out evidence-dir [-strict]
  experimentctl compare   -baseline run.json -candidate run.json [-out comparison.json]
  experimentctl reproduce -baseline run.json -candidate run.json [-out conclusion.json] [-strict]

The run command writes manifest.json, environment.json, immutable per-run evidence,
and per-run failure.json files. Compare and reproduce write their default JSON files;
use -out - to print to stdout.`)
}

func runCommand(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	manifestPath := fs.String("manifest", "", "path to suite manifest JSON")
	outDir := fs.String("out", "", "evidence output directory")
	strict := fs.Bool("strict", false, "exit non-zero if any experiment fails or environment is incomplete")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *manifestPath == "" || *outDir == "" {
		return errors.New("run requires -manifest and -out")
	}
	var manifest experimentledger.Manifest
	if err := experimentledger.ReadJSON(*manifestPath, &manifest); err != nil {
		return fmt.Errorf("read manifest: %w", err)
	}
	manifest.Environment = experimentledger.WithRuntimeDefaults(manifest.Environment)
	store, err := experimentledger.NewStore(*outDir)
	if err != nil {
		return err
	}
	evidence, err := experimentledger.RunManifest(manifest, store, experimentledger.MockRunner{})
	if err != nil {
		return err
	}
	fmt.Printf("suite=%s success=%d failed=%d environment_complete=%t\n",
		evidence.Suite, evidence.SuccessCount, evidence.FailureCount, evidence.EnvironmentComplete)
	if *strict && (evidence.FailureCount > 0 || !evidence.EnvironmentComplete) {
		return errors.New("strict mode: failures or incomplete environment detected")
	}
	return nil
}

func compareCommand(args []string) error {
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	baselinePath := fs.String("baseline", "", "baseline run JSON or directory")
	candidatePath := fs.String("candidate", "", "candidate run JSON or directory")
	outPath := fs.String("out", "comparison.json", "comparison JSON output path; - means stdout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *baselinePath == "" || *candidatePath == "" {
		return errors.New("compare requires -baseline and -candidate")
	}
	baseline, err := experimentledger.LoadRun(*baselinePath)
	if err != nil {
		return fmt.Errorf("load baseline: %w", err)
	}
	candidate, err := experimentledger.LoadRun(*candidatePath)
	if err != nil {
		return fmt.Errorf("load candidate: %w", err)
	}
	cmp := experimentledger.CompareRuns(baseline, candidate)
	return emitJSON(cmp, *outPath)
}

func reproduceCommand(args []string) error {
	fs := flag.NewFlagSet("reproduce", flag.ContinueOnError)
	baselinePath := fs.String("baseline", "", "baseline run JSON or directory")
	candidatePath := fs.String("candidate", "", "candidate run JSON or directory")
	outPath := fs.String("out", "conclusion.json", "conclusion JSON output path; - means stdout")
	strict := fs.Bool("strict", false, "exit non-zero unless the conclusion is reproduced")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *baselinePath == "" || *candidatePath == "" {
		return errors.New("reproduce requires -baseline and -candidate")
	}
	baseline, err := experimentledger.LoadRun(*baselinePath)
	if err != nil {
		return fmt.Errorf("load baseline: %w", err)
	}
	candidate, err := experimentledger.LoadRun(*candidatePath)
	if err != nil {
		return fmt.Errorf("load candidate: %w", err)
	}
	conclusion := experimentledger.Reproduce(baseline, candidate)
	if err := emitJSON(conclusion, *outPath); err != nil {
		return err
	}
	if *strict && conclusion.Conclusion != experimentledger.ConclusionReproduced {
		return fmt.Errorf("strict mode: conclusion is %s", conclusion.Conclusion)
	}
	return nil
}

func emitJSON(value any, path string) error {
	if path == "" || path == "-" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(value)
	}
	if err := experimentledger.WriteJSONAtomic(path, value); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "wrote", path)
	return nil
}
