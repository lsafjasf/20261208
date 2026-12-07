package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
)

func main() {
	if err := runCLI(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "schemaguard:", err)
		os.Exit(1)
	}
}

func runCLI(args []string) error {
	command := "demo"
	rest := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command = args[0]
		rest = args[1:]
	}
	if command == "help" || command == "-h" || command == "--help" {
		printUsage()
		return nil
	}

	fs := flag.NewFlagSet("schemaguard "+command, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	root := fs.String("root", DefaultArtifactDir, "artifact root directory")
	runID := fs.String("run", "", "demo run id to roll back (rollback command; default: latest basis)")
	if err := fs.Parse(rest); err != nil {
		return err
	}

	switch command {
	case "demo":
		evidence, basis, err := RunDemo(*root)
		if err != nil {
			return err
		}
		printDemoSummary(evidence, basis)
		return nil
	case "rollback":
		evidence, err := RunRollback(*root, *runID)
		if err != nil {
			return err
		}
		fmt.Println(evidence.Message)
		fmt.Printf("rollback evidence: %s\n", evidence.RunID)
		fmt.Printf("evidence file:     %s/runs/%s.json\n", evidence.ArtifactRoot, evidence.RunID)
		return nil
	case "verify":
		return RunVerify(*root)
	default:
		return fmt.Errorf("unknown command %q (expected demo, rollback or verify)", command)
	}
}

func printDemoSummary(evidence *RunEvidence, basis *RollbackBasis) {
	s := evidence.Plan.Summary
	vc := evidence.Plan.VersionComparison
	fmt.Printf("schemaguard demo complete: %s\n", evidence.RunID)
	fmt.Printf("schema: %s %s -> %s\n", vc.SchemaID, vc.OldVersion, vc.NewVersion)
	fmt.Printf("tasks: %d total (%d running, %d active); running tasks touching changed fields: %d\n",
		len(vc.Tasks), s.RunningTasks, s.ActiveTasks, s.RunningAffectedTasks)
	fmt.Printf("mappings: %d total | auto %d | blocked %d | watch %d | no-impact %d\n",
		s.TotalStructuralMappings, s.AutoMigratable, s.Blockers, s.Watchlist, s.NoImpact)
	fmt.Printf("gates: fullMigrationAllowed=%t automaticSubsetAllowed=%t openStructuralRisk=%t\n",
		s.FullMigrationAllowed, s.AutomaticSubsetAllowed, s.OpenStructuralRisk)
	fmt.Printf("risk: %s\n", s.RiskMessage)
	fmt.Println("artifacts:")
	fmt.Printf("  structural mapping : %s\n", basis.MappingPath)
	fmt.Printf("  migration output   : %s\n", basis.MigratedRecordsPath)
	fmt.Printf("  rollback basis     : %s\n", basisLatestPath(evidence))
	fmt.Printf("  per-run evidence   : %s/runs/%s.json\n", evidence.ArtifactRoot, evidence.RunID)
	fmt.Printf("rollback with: schemaguard rollback --run %s\n", evidence.RunID)
}

func basisLatestPath(evidence *RunEvidence) string {
	return evidence.ArtifactRoot + "/rollback_basis.json"
}

func printUsage() {
	fmt.Println(`schemaguard - schema version vs task dependency migration guard (Go 1.24 standard library only)

Usage:
  schemaguard [demo] [--root DIR]          Compare schema versions with task
                                           dependencies, classify mappings,
                                           run the automatic subset migration,
                                           write mapping + rollback basis +
                                           per-run evidence JSON.
  schemaguard rollback [--run RUN_ID] [--root DIR]
                                           Verify the snapshot hash and restore
                                           the original records; append a new
                                           rollback run evidence.
  schemaguard verify [--root DIR]          Re-check index hashes and basis chain.

Flags:
  --root DIR   Artifact root (default: artifacts)
  --run ID     Demo run id for rollback (default: latest rollback_basis.json)`)
}
