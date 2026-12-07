package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gradingversion/grader"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "grader:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		printUsage()
		return nil
	}
	command := "demo"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		command = args[0]
		args = args[1:]
	}
	switch command {
	case "demo":
		return runDemo(args)
	case "mock":
		return runMock(args)
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		printUsage()
		return fmt.Errorf("unknown command %q", command)
	}
}

func runDemo(args []string) error {
	flags := flag.NewFlagSet("demo", flag.ContinueOnError)
	storeRoot := flags.String("store", "artifacts/version-store", "version and snapshot store directory")
	reportPath := flags.String("report", "artifacts/grading-evidence.json", "combined evidence output")
	hiddenPath := flags.String("hidden", "artifacts/hidden-sample-results.json", "hidden sample output")
	rollbackPath := flags.String("rollback", "artifacts/rollback-evidence.json", "rollback evidence output")
	mockPath := flags.String("mock", "artifacts/mock-dataset.json", "generated mock dataset output")
	reset := flags.Bool("reset", true, "reset the version store before running")
	if err := flags.Parse(args); err != nil {
		return err
	}

	report, err := grader.RunDemo(grader.DemoOptions{
		StoreRoot:    *storeRoot,
		ReportPath:   *reportPath,
		HiddenPath:   *hiddenPath,
		RollbackPath: *rollbackPath,
		MockPath:     *mockPath,
		ResetStore:   *reset,
	})
	if err != nil {
		return err
	}
	fmt.Printf("preflight=%t hidden_consistent=%t class_decision=%s rollback_checks=%t\n",
		report.Preflight.OK,
		report.HiddenGate.Consistent,
		report.ClassResult.Decision,
		report.Rollback != nil && report.Rollback.AllChecksPassed,
	)
	return nil
}

func runMock(args []string) error {
	flags := flag.NewFlagSet("mock", flag.ContinueOnError)
	output := flags.String("out", "artifacts/mock-dataset.json", "mock dataset output")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*output), 0o755); err != nil {
		return err
	}
	scenario := grader.BuildMockScenario()
	dataset := grader.MockDataset{
		GeneratedAt:   time.Now().UTC(),
		Profiles:      grader.MockProfileNames(),
		ClassAnswers:  scenario.ClassAnswers,
		HiddenSamples: scenario.CurrentVersion.HiddenSamples,
	}
	saved, err := grader.WriteJSONFile(*output, dataset)
	if err != nil {
		return err
	}
	fmt.Printf("wrote mock dataset %s (%s)\n", saved.Path, saved.SHA256)
	return nil
}

func printUsage() {
	fmt.Print(`grader commands:
  demo   run validation, hidden gate, affected reevaluation, and rollback
  mock   write deterministic local mock answers

Use "grader demo -h" or "grader mock -h" for command flags.
`)
}
