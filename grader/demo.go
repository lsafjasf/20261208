package grader

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type DemoOptions struct {
	StoreRoot    string
	ReportPath   string
	HiddenPath   string
	RollbackPath string
	MockPath     string
	ResetStore   bool
}

type DemoArtifacts struct {
	MockDataset       SavedFile  `json:"mock_dataset"`
	HiddenSamples     SavedFile  `json:"hidden_samples"`
	RollbackEvidence  *SavedFile `json:"rollback_evidence,omitempty"`
	BaselineVersion   SavedFile  `json:"baseline_version"`
	ProposedVersion   *SavedFile `json:"proposed_version,omitempty"`
	BaselineSnapshot  SavedFile  `json:"baseline_snapshot"`
	CurrentActivation SavedFile  `json:"current_activation"`
}

type DemoReport struct {
	Schema          string                  `json:"schema"`
	GeneratedAt     time.Time               `json:"generated_at"`
	Isolation       string                  `json:"isolation"`
	StoreRoot       string                  `json:"store_root"`
	CurrentVersion  string                  `json:"current_version"`
	ProposedVersion string                  `json:"proposed_version"`
	Preflight       PreflightReport         `json:"preflight"`
	HiddenGate      HiddenGateReport        `json:"hidden_gate"`
	ClassResult     ClassReevaluationReport `json:"class_reevaluation"`
	Rollback        *RollbackEvidence       `json:"rollback,omitempty"`
	Artifacts       DemoArtifacts           `json:"artifacts"`
}

func RunDemo(options DemoOptions) (DemoReport, error) {
	scenario := BuildMockScenario()
	if err := prepareDirectories(options); err != nil {
		return DemoReport{}, err
	}
	if err := os.Remove(options.RollbackPath); err != nil && !os.IsNotExist(err) {
		return DemoReport{}, fmt.Errorf("clear previous rollback evidence: %w", err)
	}
	if options.ResetStore {
		if err := os.RemoveAll(options.StoreRoot); err != nil {
			return DemoReport{}, fmt.Errorf("reset version store: %w", err)
		}
	}
	store, err := NewStore(options.StoreRoot)
	if err != nil {
		return DemoReport{}, err
	}

	mockArtifact := MockDataset{
		GeneratedAt:   time.Now().UTC(),
		Profiles:      MockProfileNames(),
		ClassAnswers:  scenario.ClassAnswers,
		HiddenSamples: scenario.CurrentVersion.HiddenSamples,
	}
	mockFile, err := WriteJSONFile(options.MockPath, mockArtifact)
	if err != nil {
		return DemoReport{}, fmt.Errorf("write mock dataset: %w", err)
	}

	baselineFile, err := store.SaveVersion(scenario.CurrentVersion)
	if err != nil {
		return DemoReport{}, fmt.Errorf("save baseline version: %w", err)
	}
	if _, err := store.Activate(scenario.CurrentVersion.ID); err != nil {
		return DemoReport{}, fmt.Errorf("activate baseline version: %w", err)
	}

	snapshot := ResultSnapshot{
		ID:        "before-v2",
		VersionID: scenario.CurrentVersion.ID,
		CreatedAt: time.Now().UTC(),
		Results:   cloneResults(scenario.InitialResults),
	}
	snapshotFile, err := store.SaveSnapshot(snapshot)
	if err != nil {
		return DemoReport{}, fmt.Errorf("save pre-reevaluation snapshot: %w", err)
	}

	allAnswers := append(append([]Answer{}, scenario.ClassAnswers...), hiddenAnswers(scenario.ProposedVersion)...)
	preflight := Preflight(
		scenario.ProposedVersion.Rubric,
		allAnswers,
		scenario.ProposedVersion.TeacherAdjustments,
	)
	hiddenGate := EvaluateHiddenSamples(scenario.ProposedVersion, preflight)

	hiddenFile, err := WriteJSONFile(options.HiddenPath, HiddenSampleArtifact{
		Schema:      "hidden-sample-results/v1",
		GeneratedAt: time.Now().UTC(),
		VersionID:   scenario.ProposedVersion.ID,
		Gate:        hiddenGate,
	})
	if err != nil {
		return DemoReport{}, fmt.Errorf("write hidden sample results: %w", err)
	}

	report := DemoReport{
		Schema:          "grading-governance-demo/v1",
		GeneratedAt:     time.Now().UTC(),
		Isolation:       "local deterministic mock; Go standard library only",
		StoreRoot:       options.StoreRoot,
		CurrentVersion:  scenario.CurrentVersion.ID,
		ProposedVersion: scenario.ProposedVersion.ID,
		Preflight:       preflight,
		HiddenGate:      hiddenGate,
		Artifacts: DemoArtifacts{
			MockDataset:      mockFile,
			HiddenSamples:    hiddenFile,
			BaselineVersion:  baselineFile,
			BaselineSnapshot: snapshotFile,
		},
	}

	var proposedFile *SavedFile
	var classReport ClassReevaluationReport
	working := cloneResults(scenario.InitialResults)
	if hiddenGate.Consistent && hiddenGate.PreflightOK {
		savedProposed, err := store.SaveVersion(scenario.ProposedVersion)
		if err != nil {
			return DemoReport{}, fmt.Errorf("save proposed version bundle: %w", err)
		}
		proposedFile = &savedProposed
		if _, err := store.Activate(scenario.ProposedVersion.ID); err != nil {
			return DemoReport{}, fmt.Errorf("activate proposed version: %w", err)
		}
		working = ApplyTeacherAdjustments(working, scenario.ProposedVersion.TeacherAdjustments)
		working, classReport = ReevaluateAffected(
			scenario.CurrentVersion,
			scenario.ProposedVersion,
			scenario.ClassAnswers,
			working,
			hiddenGate,
		)
	} else {
		classReport = ClassReevaluationReport{
			GatePassed: false,
			Diff:       DiffRubrics(scenario.CurrentVersion.Rubric, scenario.ProposedVersion.Rubric),
			Decision:   "skipped_hidden_gate_blocked",
		}
	}
	report.ClassResult = classReport
	report.Artifacts.ProposedVersion = proposedFile

	if classReport.GatePassed {
		activationFile, err := store.Activate(scenario.CurrentVersion.ID)
		if err != nil {
			return DemoReport{}, fmt.Errorf("activate baseline for rollback: %w", err)
		}
		rollback := BuildRollbackEvidence(
			scenario.ProposedVersion,
			scenario.CurrentVersion,
			snapshot,
			snapshotFile,
			baselineFile,
			activationFile,
		)
		rollbackFile, err := WriteJSONFile(options.RollbackPath, rollback)
		if err != nil {
			return DemoReport{}, fmt.Errorf("write rollback evidence: %w", err)
		}
		report.Rollback = &rollback
		report.Artifacts.RollbackEvidence = &rollbackFile
		report.Artifacts.CurrentActivation = activationFile
		report.CurrentVersion = scenario.CurrentVersion.ID
	}

	reportFile, err := WriteJSONFile(options.ReportPath, report)
	if err != nil {
		return DemoReport{}, fmt.Errorf("write demo report: %w", err)
	}
	fmt.Printf("wrote report %s (%s)\n", reportFile.Path, reportFile.SHA256)
	return report, nil
}

func prepareDirectories(options DemoOptions) error {
	paths := []string{
		options.StoreRoot,
		filepath.Dir(options.ReportPath),
		filepath.Dir(options.HiddenPath),
		filepath.Dir(options.RollbackPath),
		filepath.Dir(options.MockPath),
	}
	for _, path := range paths {
		if err := os.MkdirAll(path, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", path, err)
		}
	}
	return nil
}

func hiddenAnswers(version VersionBundle) []Answer {
	answers := make([]Answer, 0, len(version.HiddenSamples))
	for _, sample := range version.HiddenSamples {
		answers = append(answers, sample.Answer)
	}
	return answers
}
