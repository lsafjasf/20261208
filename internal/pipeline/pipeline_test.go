package pipeline

import (
	"os"
	"path/filepath"
	"testing"

	"joinaudit/internal/guard"
	"joinaudit/internal/mockgen"
	"joinaudit/internal/report"
)

func TestEndToEndProceedAndTraceability(t *testing.T) {
	root := t.TempDir()
	if _, err := mockgen.Generate(root); err != nil {
		t.Fatal(err)
	}

	out, err := Run(Options{
		Root: root, LeftID: "left_orders", RightID: "right_customers", Role: "analyst",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Decision.Outcome != guard.DecisionProceed {
		t.Fatalf("outcome = %s, want PROCEED", out.Decision.Outcome)
	}
	if out.Diff.AfterRows != 13 || out.Diff.QuarantinedRows != 2 {
		t.Fatalf("diff counters wrong: %+v", out.Diff)
	}
	if !report.AllTraceOK(out.Samples) {
		t.Fatalf("traceability failed: %+v", out.Samples)
	}

	joined := filepath.Join(out.OutDir, "joined_rows.json")
	if _, err := os.Stat(joined); err != nil {
		t.Fatalf("released artifact missing: %v", err)
	}
}

func TestCapBreachQuarantinesArtifacts(t *testing.T) {
	root := t.TempDir()
	if _, err := mockgen.Generate(root); err != nil {
		t.Fatal(err)
	}

	out, err := Run(Options{
		Root: root, LeftID: "left_orders", RightID: "right_customers",
		Role: "analyst", MultiplierCap: 1.1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Decision.Outcome != guard.DecisionHeld {
		t.Fatalf("outcome = %s, want HELD", out.Decision.Outcome)
	}

	released := filepath.Join(root, "out", "released")
	if entries, _ := os.ReadDir(released); len(entries) != 0 {
		t.Fatalf("released dataset must stay empty on hold, got %v", entries)
	}
	quarantined := filepath.Join(root, "out", "quarantined", out.JoinID, "diff_report.json")
	if _, err := os.Stat(quarantined); err != nil {
		t.Fatalf("quarantined artifact missing: %v", err)
	}
}

func TestUnknownRoleRejected(t *testing.T) {
	root := t.TempDir()
	if _, err := mockgen.Generate(root); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(Options{
		Root: root, LeftID: "left_orders", RightID: "right_customers", Role: "ghost",
	}); err == nil {
		t.Fatal("unknown role must be rejected")
	}
}
