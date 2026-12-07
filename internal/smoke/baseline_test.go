package smoke

import (
	"testing"
)

func TestOldVersionBaselineIsComparisonOnly(t *testing.T) {
	server := newMockServer(t, "v1.0.0")
	probes := healthProbes(server.URL)
	cfgV1 := testConfig(t, server.URL, "v1.0.0", probes)
	cfgV2 := testConfig(t, server.URL, "v2.0.0", probes)
	outDir := t.TempDir()

	seedV1 := runAt(t, cfgV1, outDir, true, "seed-v1")
	if !seedV1.Report.Passed {
		t.Fatalf("v1 seed should pass: %v", seedV1.Report.Reasons)
	}

	checkV2 := runAt(t, cfgV2, outDir, false, "check-v2-no-baseline")
	if checkV2.Report.Passed || checkV2.Receipt.Issued {
		t.Fatalf("v2 must not pass without a v2 baseline: %+v", checkV2.Comparison)
	}
	if checkV2.Comparison.BaselineSource != BaselineSourceMissing {
		t.Fatalf("expected missing baseline, got %q", checkV2.Comparison.BaselineSource)
	}
	if !hasComparisonFailure(checkV2.Comparison, "baseline_missing") {
		t.Fatalf("missing baseline must be a gate failure: %+v", checkV2.Comparison.GateFailures)
	}
	if len(checkV2.Comparison.OldVersions) != 1 {
		t.Fatalf("old version result should be retained: %+v", checkV2.Comparison.OldVersions)
	}
	old := checkV2.Comparison.OldVersions[0]
	if old.Version != "v1.0.0" || old.UsedForGate || !old.Healthy {
		t.Fatalf("old baseline must be comparison-only and healthy: %+v", old)
	}
	for _, probe := range checkV2.Comparison.Probes {
		if probe.UsedForGate {
			t.Fatalf("probe %s must not use an old-version baseline", probe.Name)
		}
	}

	seedV2 := runAt(t, cfgV2, outDir, true, "seed-v2")
	if !seedV2.Report.Passed {
		t.Fatalf("v2 seed should pass: %v", seedV2.Report.Reasons)
	}
	checkV2 = runAt(t, cfgV2, outDir, false, "check-v2-with-baseline")
	if !checkV2.Report.Passed || !checkV2.Receipt.Issued {
		t.Fatalf("v2 check should use v2 baseline: %v", checkV2.Report.Reasons)
	}
	if checkV2.Comparison.BaselineVersion != "v2.0.0" || checkV2.Comparison.BaselineRunID != "seed-v2" {
		t.Fatalf("baseline must be same-version previous attempt: %+v", checkV2.Comparison)
	}
	if len(checkV2.Comparison.OldVersions) == 0 || checkV2.Comparison.OldVersions[0].UsedForGate {
		t.Fatal("old version results must still be comparison-only after a v2 baseline exists")
	}
}

func TestPreviousFailedAttemptCannotBeMaskedByOldBaseline(t *testing.T) {
	server := newMockServer(t, "v1.0.0")
	healthy := testConfig(t, server.URL, "v1.0.0", healthProbes(server.URL))
	broken := testConfig(t, server.URL, "v1.0.0", anomalyProbes(server.URL))
	outDir := t.TempDir()

	runAt(t, healthy, outDir, true, "seed-v1")
	passed := runAt(t, healthy, outDir, false, "check-healthy")
	if !passed.Receipt.Issued {
		t.Fatalf("healthy check should issue a receipt: %v", passed.Report.Reasons)
	}
	failed := runAt(t, broken, outDir, false, "check-broken")
	if failed.Report.Passed {
		t.Fatalf("broken check should fail: %+v", failed.Report.Summary)
	}

	afterFailure := runAt(t, healthy, outDir, false, "check-after-failure")
	if afterFailure.Report.Passed || afterFailure.Receipt.Issued {
		t.Fatal("a failed previous attempt must block reuse of an older healthy baseline")
	}
	if afterFailure.Comparison.BaselineSource != BaselineSourcePreviousUnhealthy {
		t.Fatalf("expected previous unhealthy baseline source, got %q", afterFailure.Comparison.BaselineSource)
	}
	if !hasComparisonFailure(afterFailure.Comparison, "previous_attempt_unhealthy") {
		t.Fatalf("previous unhealthy attempt must be a gate failure: %+v", afterFailure.Comparison.GateFailures)
	}
}

func hasComparisonFailure(report ComparisonReport, code string) bool {
	for _, failure := range report.GateFailures {
		if failure.Code == code {
			return true
		}
	}
	return false
}
