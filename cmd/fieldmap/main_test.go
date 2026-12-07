package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCLIDemoAndQueryGate(t *testing.T) {
	dir := t.TempDir()
	ledgerPath := filepath.Join(dir, "ledger.json")
	reportPath := filepath.Join(dir, "report.json")

	if code := run([]string{"demo", "-state", ledgerPath, "-report", reportPath}); code != 0 {
		t.Fatalf("demo exit code = %d, want 0", code)
	}
	if _, err := os.Stat(reportPath); err != nil {
		t.Fatalf("demo report not written: %v", err)
	}
	if code := run([]string{"query", "-state", ledgerPath, "-metric", "avg_order_gmv"}); code != 0 {
		t.Fatalf("confirmed query exit code = %d, want 0", code)
	}

	freshLedger := filepath.Join(dir, "fresh.json")
	if code := run([]string{"scan", "-state", freshLedger}); code != 0 {
		t.Fatalf("scan exit code = %d, want 0", code)
	}
	if code := run([]string{"query", "-state", freshLedger}); code != 3 {
		t.Fatalf("unconfirmed query exit code = %d, want 3", code)
	}
}
