package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"smokecheck/internal/smoke"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "check":
		os.Exit(runCommand(false, os.Args[2:]))
	case "seed":
		os.Exit(runCommand(true, os.Args[2:]))
	case "gate":
		os.Exit(gateCommand(os.Args[2:]))
	case "mock":
		os.Exit(mockCommand(os.Args[2:]))
	case "help", "-h", "--help":
		usage()
	case "version", "--version":
		fmt.Println(smoke.SchemaVersion)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func runCommand(seed bool, args []string) int {
	name := "check"
	if seed {
		name = "seed"
	}
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	configPath := fs.String("config", "", "smoke check config JSON")
	outDir := fs.String("out", "artifacts/smoke", "output directory for JSON evidence")
	baselinePath := fs.String("baselines", "", "baseline history JSON (defaults to <out>/baselines.json)")
	runID := fs.String("run-id", "", "explicit run id")
	_ = fs.Parse(args)
	if *configPath == "" {
		fmt.Fprintln(os.Stderr, "-config is required")
		return 2
	}

	cfg, err := smoke.LoadConfig(*configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	result, err := smoke.RunCheck(context.Background(), cfg, smoke.RunOptions{
		OutDir:       *outDir,
		BaselinePath: *baselinePath,
		RunID:        *runID,
		Seed:         seed,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	output := runOutput{
		RunID:         result.Report.RunID,
		Seed:          result.Report.Seed,
		Passed:        result.Report.Passed,
		ReceiptIssued: result.Receipt.Issued,
		ReceiptID:     result.Receipt.ReceiptID,
		Summary:       result.Report.Summary,
		Reasons:       result.Report.Reasons,
		Files:         result.Files,
	}
	printJSON(output)
	if !result.Report.Passed {
		return 2
	}
	return 0
}

type runOutput struct {
	RunID         string            `json:"run_id"`
	Seed          bool              `json:"seed"`
	Passed        bool              `json:"passed"`
	ReceiptIssued bool              `json:"receipt_issued"`
	ReceiptID     string            `json:"receipt_id"`
	Summary       smoke.Summary     `json:"summary"`
	Reasons       []string          `json:"reasons"`
	Files         map[string]string `json:"files"`
}

func gateCommand(args []string) int {
	fs := flag.NewFlagSet("gate", flag.ExitOnError)
	receiptPath := fs.String("receipt", "", "successful release receipt JSON")
	runPath := fs.String("run", "", "run report JSON (defaults to sibling run.json)")
	baselinePath := fs.String("baselines", "", "baseline history JSON (defaults to sibling baselines.json)")
	outDir := fs.String("out", "", "optional directory for gate-decision.json")
	expectService := fs.String("service", "", "expected service")
	expectVersion := fs.String("version", "", "expected release version")
	expectRelease := fs.String("release", "", "expected release id")
	expectRun := fs.String("run-id", "", "expected run id")
	current := fs.Int("current-traffic", 0, "current traffic percent")
	target := fs.Int("target-traffic", 100, "requested traffic percent")
	_ = fs.Parse(args)
	if *receiptPath == "" {
		fmt.Fprintln(os.Stderr, "-receipt is required")
		return 2
	}
	if *current < 0 || *current > 100 || *target < 0 || *target > 100 {
		fmt.Fprintln(os.Stderr, "traffic percentages must be between 0 and 100")
		return 2
	}

	decision := smoke.EvaluateGate(smoke.GateOptions{
		ReceiptPath:       *receiptPath,
		RunReportPath:     *runPath,
		BaselinePath:      *baselinePath,
		ExpectedService:   *expectService,
		ExpectedVersion:   *expectVersion,
		ExpectedReleaseID: *expectRelease,
		ExpectedRunID:     *expectRun,
		CurrentPercent:    *current,
		TargetPercent:     *target,
	})
	if *outDir != "" {
		path := filepath.Join(*outDir, smoke.FileGate)
		if err := smoke.WriteJSONFile(path, decision); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	printJSON(decision)
	if !decision.Allowed {
		return 3
	}
	return 0
}

func mockCommand(args []string) int {
	fs := flag.NewFlagSet("mock", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:18080", "listen address")
	version := fs.String("version", "v1.0.0", "mock service version")
	_ = fs.Parse(args)
	server := &http.Server{
		Addr:              *addr,
		Handler:           smoke.MockHandler(*version),
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Printf("mock %s listening on http://%s\n", *version, *addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func printJSON(value any) {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}

func usage() {
	fmt.Println(`smokecheck - version-aware read-only smoke checks

Usage:
  smokecheck seed   -config probes.json -out artifacts/smoke [options]
  smokecheck check  -config probes.json -out artifacts/smoke [options]
  smokecheck gate   -receipt artifacts/smoke/receipt.json [options]
  smokecheck mock   [-addr 127.0.0.1:18080] [-version v1.0.0]

Exit codes:
  0  passed / traffic expansion allowed
  2  smoke check failed
  3  gate denied: traffic must not expand`)
}
