package drill_test

import (
	"testing"
	"time"

	"policyreview/internal/drill"
	"policyreview/internal/model"
	"policyreview/internal/store"
)

func TestRunProducesScopedLifecycleEvidence(t *testing.T) {
	bundle, report := drill.Run(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))
	for _, check := range report.Checks {
		if !check.Passed {
			t.Fatalf("drill check %s failed: %s", check.Name, check.Detail)
		}
	}
	if report.InitialIssueCount[model.OutcomeMissing] == 0 ||
		report.InitialIssueCount[model.OutcomeInsufficientExplanation] == 0 ||
		report.InitialIssueCount[model.OutcomeExpiredEvidence] == 0 {
		t.Fatalf("distinct issue counts were not preserved: %#v", report.InitialIssueCount)
	}
	dir := t.TempDir()
	destination := store.New(dir)
	if err := destination.Save(bundle); err != nil {
		t.Fatal(err)
	}
	if err := destination.SaveDrill(report); err != nil {
		t.Fatal(err)
	}
	loaded, err := destination.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Supplementals.Results) != 1 {
		t.Fatalf("supplemental results = %d, want 1", len(loaded.Supplementals.Results))
	}
	if len(loaded.Permissions.Controls) != 5 {
		t.Fatalf("permission basis records = %d, want 5", len(loaded.Permissions.Controls))
	}
}
