package demo_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fieldmap/internal/demo"
	"fieldmap/internal/fieldmap"
)

func TestRunWithOptionsWritesCompletePersistentArtifacts(t *testing.T) {
	dir := t.TempDir()
	ledgerPath := filepath.Join(dir, "nested", "ledger.json")
	reportPath := filepath.Join(dir, "nested", "report.json")
	now := time.Date(2026, 12, 8, 8, 0, 0, 0, time.UTC)

	result, err := demo.RunWithOptions(demo.Options{
		LedgerPath: ledgerPath,
		ReportPath: reportPath,
		Now:        now,
	})
	if err != nil {
		t.Fatalf("RunWithOptions: %v", err)
	}
	if result.Report.Format != fieldmap.ReportFormat {
		t.Fatalf("report format = %q", result.Report.Format)
	}
	summary := result.Report.Summary
	if summary.ConfirmedMappingCount != 2 {
		t.Fatalf("confirmed mappings = %d, want 2", summary.ConfirmedMappingCount)
	}
	if summary.SeparatedMappingCount != 4 {
		t.Fatalf("separated mappings = %d, want 4", summary.SeparatedMappingCount)
	}
	if summary.FailedAttemptCount != 2 {
		t.Fatalf("failed attempts = %d, want 2", summary.FailedAttemptCount)
	}
	if summary.BlockedQueryCount != 1 || summary.AllowedQueryCount != 1 {
		t.Fatalf("query audit counts blocked=%d allowed=%d", summary.BlockedQueryCount, summary.AllowedQueryCount)
	}
	if summary.FinalMetricValue == nil || *summary.FinalMetricValue != 320 {
		t.Fatalf("final metric = %+v, want 320", summary.FinalMetricValue)
	}
	if result.Report.BlockedQueryBeforeConfirmation == nil || result.Report.BlockedQueryBeforeConfirmation.Allowed {
		t.Fatal("report must retain the pre-confirmation blocked query")
	}
	if len(result.Report.StaleSplitBeforeConfirmation) != 2 {
		t.Fatalf("stale pairs = %d, want GMV and denominator rename", len(result.Report.StaleSplitBeforeConfirmation))
	}

	ledgerBytes, err := os.ReadFile(ledgerPath)
	if err != nil {
		t.Fatalf("read ledger artifact: %v", err)
	}
	var persisted fieldmap.Ledger
	if err := json.Unmarshal(ledgerBytes, &persisted); err != nil {
		t.Fatalf("ledger JSON invalid: %v", err)
	}
	loaded, err := fieldmap.LoadLedger(ledgerPath)
	if err != nil {
		t.Fatalf("LoadLedger: %v", err)
	}
	if len(loaded.Mappings) != len(persisted.Mappings) || !loaded.Routes[0].Enabled {
		t.Fatalf("persisted ledger missing final state: mappings=%d routeEnabled=%v", len(loaded.Mappings), loaded.Routes[0].Enabled)
	}
	reportBytes, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read report artifact: %v", err)
	}
	var report map[string]any
	if err := json.Unmarshal(reportBytes, &report); err != nil {
		t.Fatalf("report JSON invalid: %v", err)
	}
	if report["format"] != fieldmap.ReportFormat {
		t.Fatalf("report JSON format = %v", report["format"])
	}
}
