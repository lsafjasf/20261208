package smoke

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPassingCheckIssuesReceiptAndGateAllowsExpansion(t *testing.T) {
	server := newMockServer(t, "v2.0.0")
	cfg := testConfig(t, server.URL, "v2.0.0", healthProbes(server.URL))
	outDir := t.TempDir()

	seed := runAt(t, cfg, outDir, true, "seed-run")
	if !seed.Report.Passed {
		t.Fatalf("seed run should pass: %v", seed.Report.Reasons)
	}
	if seed.Receipt.Issued {
		t.Fatal("seed run must not issue a release receipt")
	}

	check := runAt(t, cfg, outDir, false, "check-run")
	if !check.Report.Passed || !check.Receipt.Issued || !check.Receipt.Passed {
		t.Fatalf("check should pass and issue receipt: %v", check.Report.Reasons)
	}
	if check.Comparison.BaselineVersion != "v2.0.0" || check.Comparison.BaselineRunID != "seed-run" {
		t.Fatalf("baseline must be previous same-version attempt, got %+v", check.Comparison)
	}
	if !check.Comparison.BaselineUsedForGate {
		t.Fatal("healthy same-version baseline must be used for gate")
	}
	if !VerifyReceiptChecksum(check.Receipt) {
		t.Fatal("receipt checksum should verify")
	}
	if len(check.Rollback.Conditions) != 0 || check.Rollback.ShouldRollback {
		t.Fatalf("passing check must not request rollback: %+v", check.Rollback)
	}

	runFile := loadJSON[RunReport](t, check.Files[FileRun])
	comparisonFile := loadJSON[ComparisonReport](t, check.Files[FileComparison])
	failuresFile := loadJSON[FailuresReport](t, check.Files[FileFailures])
	rollbackFile := loadJSON[RollbackReport](t, check.Files[FileRollback])
	receiptFile := loadJSON[Receipt](t, check.Files[FileReceipt])
	if runFile.RunID != "check-run" || comparisonFile.BaselineRunID != "seed-run" {
		t.Fatal("persisted evidence does not match in-memory result")
	}
	if len(failuresFile.FailedSteps) != 0 || len(rollbackFile.Conditions) != 0 || !receiptFile.Issued {
		t.Fatal("persisted JSON evidence is inconsistent")
	}

	decision := EvaluateGate(GateOptions{
		ReceiptPath:    check.Files[FileReceipt],
		CurrentPercent: 10,
		TargetPercent:  50,
	})
	if !decision.Allowed || !decision.Traffic.Expanded || decision.Traffic.CurrentPercent != 10 {
		t.Fatalf("successful receipt should allow traffic expansion: %+v", decision)
	}

	missing := EvaluateGate(GateOptions{
		ReceiptPath:    filepath.Join(outDir, "missing-receipt.json"),
		CurrentPercent: 10,
		TargetPercent:  50,
	})
	if missing.Allowed || missing.Traffic.Expanded {
		t.Fatalf("missing receipt must block expansion: %+v", missing)
	}
	if !hasFailure(missing, "receipt_unreadable") {
		t.Fatalf("missing receipt should report receipt_unreadable: %+v", missing.Failures)
	}
}

func TestGateRejectsTamperedReceipt(t *testing.T) {
	server := newMockServer(t, "v2.1.0")
	cfg := testConfig(t, server.URL, "v2.1.0", healthProbes(server.URL))
	outDir := t.TempDir()
	runAt(t, cfg, outDir, true, "seed-run")
	check := runAt(t, cfg, outDir, false, "check-run")

	raw, err := os.ReadFile(check.Files[FileReceipt])
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	payload["probe_count"] = 99
	raw, _ = json.MarshalIndent(payload, "", "  ")
	if err := os.WriteFile(check.Files[FileReceipt], raw, 0o644); err != nil {
		t.Fatal(err)
	}

	decision := EvaluateGate(GateOptions{ReceiptPath: check.Files[FileReceipt]})
	if decision.Allowed || !hasFailure(decision, "receipt_checksum_mismatch") {
		t.Fatalf("tampered receipt must be denied: %+v", decision)
	}
	if decision.Traffic.Expanded {
		t.Fatal("tampered receipt must not expand traffic")
	}
}

func TestGateRejectsSeedReceiptAndWrongVersion(t *testing.T) {
	server := newMockServer(t, "v2.2.0")
	cfg := testConfig(t, server.URL, "v2.2.0", healthProbes(server.URL))
	outDir := t.TempDir()
	seed := runAt(t, cfg, outDir, true, "seed-run")

	decision := EvaluateGate(GateOptions{ReceiptPath: seed.Files[FileReceipt]})
	if decision.Allowed || !hasFailure(decision, "receipt_not_successful") {
		t.Fatalf("non-issued receipt must be denied: %+v", decision)
	}
	if decision.Traffic.Expanded || decision.Traffic.CurrentPercent != 0 {
		t.Fatal("denied gate must leave traffic unchanged")
	}

	check := runAt(t, cfg, outDir, false, "check-run")
	wrongVersion := EvaluateGate(GateOptions{
		ReceiptPath:     check.Files[FileReceipt],
		ExpectedVersion: "v9.9.9",
	})
	if wrongVersion.Allowed || !hasFailure(wrongVersion, "version_mismatch") {
		t.Fatalf("wrong expected version must be denied: %+v", wrongVersion)
	}
}

func hasFailure(decision GateDecision, code string) bool {
	for _, failure := range decision.Failures {
		if failure.Code == code {
			return true
		}
	}
	return false
}

func TestLoadConfigRejectsMutation(t *testing.T) {
	raw := []byte(`{
		"service": "demo-api",
		"version": "v1.0.0",
		"probes": [{"name": "mutate", "method": "POST", "url": "http://127.0.0.1:18080/api/orders"}]
	}`)
	_, err := ParseConfig(raw)
	if err == nil {
		t.Fatal("POST probe must be rejected")
	}
}
