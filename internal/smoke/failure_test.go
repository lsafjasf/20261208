package smoke

import "testing"

func TestTimeoutAndBusinessFailureAreRecordedSeparately(t *testing.T) {
	server := newMockServer(t, "v1.0.0")
	cfg := testConfig(t, server.URL, "v1.0.0", anomalyProbes(server.URL))
	outDir := t.TempDir()

	result := runAt(t, cfg, outDir, false, "check-anomalies")
	if result.Report.Passed || result.Receipt.Issued {
		t.Fatal("anomaly check must fail and withhold receipt")
	}
	if result.Report.Summary.Timeout != 1 {
		t.Fatalf("expected exactly one timeout, got %+v", result.Report.Summary)
	}
	if result.Report.Summary.BusinessFailure != 2 {
		t.Fatalf("expected two business failures, got %+v", result.Report.Summary)
	}

	failures := loadJSON[FailuresReport](t, result.Files[FileFailures])
	if len(failures.FailedSteps) != 3 {
		t.Fatalf("expected three failed steps, got %+v", failures.FailedSteps)
	}
	byName := make(map[string]FailedStep, len(failures.FailedSteps))
	for _, step := range failures.FailedSteps {
		byName[step.Step] = step
	}
	if step := byName["slow"]; step.Outcome != OutcomeTimeout || !step.Timeout || step.BusinessFailure {
		t.Fatalf("slow step must be a timeout, not a business failure: %+v", step)
	}
	if step := byName["business"]; step.Outcome != OutcomeBusinessFailure || step.Timeout || !step.BusinessFailure {
		t.Fatalf("business step must be a business failure, not a timeout: %+v", step)
	}
	if step := byName["server-error"]; step.Outcome != OutcomeBusinessFailure || step.Timeout {
		t.Fatalf("HTTP 500 step must be a business failure: %+v", step)
	}

	rollback := loadJSON[RollbackReport](t, result.Files[FileRollback])
	if !rollback.ShouldRollback {
		t.Fatal("failed release check must set should_rollback")
	}
	if !hasCondition(rollback, OutcomeTimeout) || !hasCondition(rollback, OutcomeBusinessFailure) {
		t.Fatalf("rollback conditions must distinguish timeout and business failure: %+v", rollback.Conditions)
	}
	if !hasCondition(rollback, "no_success_receipt") {
		t.Fatalf("rollback must explain missing success receipt: %+v", rollback.Conditions)
	}

	receipt := loadJSON[Receipt](t, result.Files[FileReceipt])
	if receipt.Issued || receipt.Passed || receipt.TimeoutCount != 1 || receipt.BusinessFailureCount != 2 {
		t.Fatalf("denied receipt must retain separate counters: %+v", receipt)
	}
	decision := EvaluateGate(GateOptions{ReceiptPath: result.Files[FileReceipt]})
	if decision.Allowed || !hasFailure(decision, "receipt_not_successful") {
		t.Fatalf("failed check must not pass the gate: %+v", decision)
	}
	if decision.Traffic.Expanded {
		t.Fatal("failed check must not expand traffic")
	}
}

func TestFailedSeedDoesNotRequestRollback(t *testing.T) {
	server := newMockServer(t, "v1.0.0")
	cfg := testConfig(t, server.URL, "v1.0.0", anomalyProbes(server.URL))
	outDir := t.TempDir()
	result := runAt(t, cfg, outDir, true, "seed-anomalies")

	if result.Report.Passed || result.Receipt.Issued {
		t.Fatal("failed seed must not pass or issue a receipt")
	}
	if result.Rollback.ShouldRollback {
		t.Fatal("seed attempt does not release traffic, so it must not request rollback")
	}
	if len(result.Failures.FailedSteps) != 3 {
		t.Fatalf("failed seed must still persist failed steps: %+v", result.Failures)
	}
}

func hasCondition(report RollbackReport, code string) bool {
	for _, condition := range report.Conditions {
		if condition.Code == code {
			return true
		}
	}
	return false
}
