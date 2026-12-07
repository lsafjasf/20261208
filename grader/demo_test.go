package grader

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestVersionBundleRequiresThresholdsAdjustmentsAndHiddenSamples(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	scenario := BuildMockScenario()
	bundle := scenario.CurrentVersion
	bundle.TeacherAdjustments = nil
	if _, err := store.SaveVersion(bundle); err == nil {
		t.Fatal("version without teacher adjustments was accepted")
	}
	bundle = scenario.CurrentVersion
	bundle.HiddenSamples = nil
	if _, err := store.SaveVersion(bundle); err == nil {
		t.Fatal("version without hidden samples was accepted")
	}
}

func TestRunDemoPersistsHiddenAndRollbackEvidence(t *testing.T) {
	root := t.TempDir()
	options := DemoOptions{
		StoreRoot:    filepath.Join(root, "store"),
		ReportPath:   filepath.Join(root, "grading-evidence.json"),
		HiddenPath:   filepath.Join(root, "hidden-sample-results.json"),
		RollbackPath: filepath.Join(root, "rollback-evidence.json"),
		MockPath:     filepath.Join(root, "mock-dataset.json"),
		ResetStore:   true,
	}
	report, err := RunDemo(options)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Preflight.OK {
		t.Fatalf("preflight failed: %+v", report.Preflight.Issues)
	}
	if !report.HiddenGate.Consistent {
		t.Fatalf("hidden gate failed: %+v", report.HiddenGate.BlockingReasons)
	}
	if len(report.HiddenGate.Results) != 5 {
		t.Fatalf("expected 5 hidden results, got %d", len(report.HiddenGate.Results))
	}
	if report.ClassResult.Decision != "reevaluated_affected_answers_only" {
		t.Fatalf("unexpected class decision: %s", report.ClassResult.Decision)
	}
	if report.Rollback == nil || !report.Rollback.AllChecksPassed {
		t.Fatal("rollback evidence did not pass all checks")
	}
	if report.Rollback.ToVersion != report.CurrentVersion ||
		report.Rollback.RestoredRubric.ID != "rubric-v1" {
		t.Fatal("rollback did not restore the baseline version")
	}
	if len(report.Rollback.RestoredManualRecords) != 1 {
		t.Fatalf("expected one restored manual record, got %+v", report.Rollback.RestoredManualRecords)
	}
	if report.Rollback.RestoredManualRecords[0].FinalScore != 84 {
		t.Fatal("restored manual score mismatch")
	}

	for _, path := range []string{
		options.ReportPath,
		options.HiddenPath,
		options.RollbackPath,
		options.MockPath,
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected artifact %s: %v", path, err)
		}
	}

	var hidden HiddenSampleArtifact
	readJSON(t, options.HiddenPath, &hidden)
	if hidden.Schema != "hidden-sample-results/v1" || len(hidden.Gate.Results) != 5 {
		t.Fatalf("unexpected hidden artifact: %+v", hidden)
	}

	var rollback RollbackEvidence
	readJSON(t, options.RollbackPath, &rollback)
	if !rollback.AllChecksPassed {
		t.Fatalf("rollback artifact checks failed: %+v", rollback.Checks)
	}
	if rollback.Basis.SnapshotFile.SHA256 == "" || rollback.Basis.TargetVersion.SHA256 == "" {
		t.Fatal("rollback artifact is missing file digests")
	}

	store, err := NewStore(options.StoreRoot)
	if err != nil {
		t.Fatal(err)
	}
	current, err := store.Current()
	if err != nil {
		t.Fatal(err)
	}
	if current.VersionID != "v1" {
		t.Fatalf("store current version is %q, want v1", current.VersionID)
	}
	version, err := store.LoadVersion("v2")
	if err != nil {
		t.Fatal(err)
	}
	if version.Rubric.ID != "rubric-v2" || len(version.TeacherAdjustments) == 0 {
		t.Fatal("v2 bundle lost its rubric or teacher adjustments")
	}
}

func readJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, value); err != nil {
		t.Fatal(err)
	}
}
