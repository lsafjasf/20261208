package smoke

import "fmt"

const (
	BaselineSourceMissing           = "missing_same_version_baseline"
	BaselineSourcePreviousAttempt   = "previous_attempt_same_version"
	BaselineSourcePreviousUnhealthy = "previous_attempt_unhealthy"
)

func BuildComparison(service, version, runID string, steps []StepResult, history BaselineHistory) ComparisonReport {
	report := ComparisonReport{
		Schema:       SchemaVersion,
		RunID:        runID,
		Service:      service,
		Version:      version,
		Probes:       make([]ProbeComparison, 0, len(steps)),
		OldVersions:  history.OldVersions(service, version),
		GateFailures: make([]GateFailure, 0),
	}

	baseline, found := history.LatestAttempt(service, version, runID)
	if !found {
		report.BaselineSource = BaselineSourceMissing
		report.GateFailures = append(report.GateFailures, GateFailure{
			Code:   "baseline_missing",
			Detail: fmt.Sprintf("no previous attempt found for service %q version %q", service, version),
		})
	} else {
		report.BaselineVersion = baseline.Version
		report.BaselineRunID = baseline.RunID
		report.BaselineHealthy = baseline.Healthy
		report.BaselineCompletedAt = baseline.CompletedAt
		report.BaselineUsedForGate = baseline.Healthy
		if baseline.Healthy {
			report.BaselineSource = BaselineSourcePreviousAttempt
		} else {
			report.BaselineSource = BaselineSourcePreviousUnhealthy
			report.GateFailures = append(report.GateFailures, GateFailure{
				Code:   "previous_attempt_unhealthy",
				Detail: fmt.Sprintf("previous attempt %s of %s is not a usable baseline", baseline.RunID, version),
			})
		}
	}

	for _, step := range steps {
		comparison := ProbeComparison{
			Name:           step.Name,
			CurrentOutcome: step.Outcome,
		}
		if step.Outcome != OutcomeSuccess {
			report.GateFailures = append(report.GateFailures, GateFailure{
				Code:   step.Outcome,
				Step:   step.Name,
				Detail: stepFailureDetail(step),
			})
		}

		if found {
			baselineProbe, ok := FindBaselineProbe(baseline.Probes, step.Name)
			comparison.BaselinePresent = ok
			if ok {
				comparison.BaselineOutcome = baselineProbe.Outcome
				comparison.BaselineStatus = baselineProbe.StatusCode
				comparison.BaselineLatencyMS = baselineProbe.LatencyMS
				comparison.LatencyDeltaMS = step.LatencyMS - baselineProbe.LatencyMS
				comparison.StatusChanged = step.StatusCode != baselineProbe.StatusCode
				comparison.OutcomeChanged = step.Outcome != baselineProbe.Outcome
				comparison.BodyDigestChanged = step.BodyDigest != baselineProbe.BodyDigest
				comparison.UsedForGate = baseline.Healthy && baselineProbe.Outcome == OutcomeSuccess
				if baselineProbe.Outcome != OutcomeSuccess {
					report.GateFailures = append(report.GateFailures, GateFailure{
						Code:   "baseline_probe_unhealthy",
						Step:   step.Name,
						Detail: fmt.Sprintf("baseline probe outcome is %s", baselineProbe.Outcome),
					})
				}
			} else {
				report.GateFailures = append(report.GateFailures, GateFailure{
					Code:   "baseline_probe_missing",
					Step:   step.Name,
					Detail: "same-version baseline has no value for this probe",
				})
			}
		}
		report.Probes = append(report.Probes, comparison)
	}

	report.Passed = len(report.GateFailures) == 0
	return report
}

func stepFailureDetail(step StepResult) string {
	if step.Error != "" {
		return step.Error
	}
	return fmt.Sprintf("probe finished with outcome %s", step.Outcome)
}

func GateReasons(failures []GateFailure) []string {
	reasons := make([]string, 0, len(failures))
	for _, failure := range failures {
		if failure.Step != "" {
			reasons = append(reasons, fmt.Sprintf("%s [%s]: %s", failure.Code, failure.Step, failure.Detail))
		} else {
			reasons = append(reasons, fmt.Sprintf("%s: %s", failure.Code, failure.Detail))
		}
	}
	return reasons
}
