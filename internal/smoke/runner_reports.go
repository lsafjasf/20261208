package smoke

import (
	"fmt"
	"path/filepath"
)

func buildFailuresReport(cfg Config, runID string, steps []StepResult, gateFailures []GateFailure) FailuresReport {
	report := FailuresReport{
		Schema:       SchemaVersion,
		RunID:        runID,
		Service:      cfg.Service,
		Version:      cfg.Version,
		FailedSteps:  make([]FailedStep, 0),
		GateFailures: append([]GateFailure{}, gateFailures...),
	}
	for _, step := range steps {
		if step.Outcome == OutcomeSuccess {
			continue
		}
		report.FailedSteps = append(report.FailedSteps, FailedStep{
			Step:            step.Name,
			Outcome:         step.Outcome,
			Timeout:         step.Timeout,
			BusinessFailure: step.BusinessFailure,
			StatusCode:      step.StatusCode,
			LatencyMS:       step.LatencyMS,
			Error:           step.Error,
		})
	}
	return report
}

func buildRollbackReport(cfg Config, runID string, steps []StepResult, comparison ComparisonReport, passed, seed bool) RollbackReport {
	report := RollbackReport{
		Schema:         SchemaVersion,
		RunID:          runID,
		Service:        cfg.Service,
		Version:        cfg.Version,
		ShouldRollback: !seed && !passed,
		Conditions:     make([]RollbackCondition, 0),
	}
	if seed {
		return report
	}
	for _, step := range steps {
		if step.Outcome == OutcomeSuccess {
			continue
		}
		report.Conditions = append(report.Conditions, RollbackCondition{
			Code:   step.Outcome,
			Step:   step.Name,
			Detail: stepFailureDetail(step),
		})
	}
	for _, failure := range comparison.GateFailures {
		if IsProbeOutcome(failure.Code) {
			continue
		}
		report.Conditions = append(report.Conditions, RollbackCondition{
			Code:   failure.Code,
			Step:   failure.Step,
			Detail: failure.Detail,
		})
	}
	if !passed {
		report.Conditions = append(report.Conditions, RollbackCondition{
			Code:   "no_success_receipt",
			Detail: "traffic must not expand until a successful receipt is issued",
		})
	}
	return report
}

func persistResult(options RunOptions, result *Result) error {
	files := map[string]string{
		FileRun:        filepath.Join(options.OutDir, FileRun),
		FileComparison: filepath.Join(options.OutDir, FileComparison),
		FileFailures:   filepath.Join(options.OutDir, FileFailures),
		FileRollback:   filepath.Join(options.OutDir, FileRollback),
		FileReceipt:    filepath.Join(options.OutDir, FileReceipt),
		FileBaselines:  options.BaselinePath,
	}
	writes := []struct {
		path  string
		value any
	}{
		{files[FileRun], result.Report},
		{files[FileComparison], result.Comparison},
		{files[FileFailures], result.Failures},
		{files[FileRollback], result.Rollback},
		{files[FileReceipt], result.Receipt},
		{files[FileBaselines], result.Baselines},
	}
	for _, write := range writes {
		if err := writeJSON(write.path, write.value); err != nil {
			return fmt.Errorf("persist %s: %w", write.path, err)
		}
	}
	result.Files = files
	return nil
}
