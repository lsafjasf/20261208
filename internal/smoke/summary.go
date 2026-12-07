package smoke

func Summarize(steps []StepResult) Summary {
	var summary Summary
	summary.Total = len(steps)
	for _, step := range steps {
		switch step.Outcome {
		case OutcomeSuccess:
			summary.Success++
		case OutcomeTimeout:
			summary.Timeout++
		case OutcomeBusinessFailure:
			summary.BusinessFailure++
		case OutcomeTransportError:
			summary.TransportError++
		case OutcomeLatencyBudgetExceeded:
			summary.LatencyBudgetExceeded++
		}
	}
	summary.Failed = summary.Total - summary.Success
	return summary
}

func BaselineProbes(steps []StepResult) []BaselineProbe {
	probes := make([]BaselineProbe, 0, len(steps))
	for _, step := range steps {
		probes = append(probes, BaselineProbe{
			Name:       step.Name,
			Outcome:    step.Outcome,
			StatusCode: step.StatusCode,
			LatencyMS:  step.LatencyMS,
			BodyDigest: step.BodyDigest,
		})
	}
	return probes
}

func AllSuccessful(steps []StepResult) bool {
	for _, step := range steps {
		if step.Outcome != OutcomeSuccess {
			return false
		}
	}
	return true
}
