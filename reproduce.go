package experimentledger

import (
	"fmt"
	"sort"
	"time"
)

const (
	ConclusionReproduced = "reproduced"
	ConclusionPartial    = "partial_reproduction"
	ConclusionNotRepro   = "not_reproduced"
)

func Reproduce(baseline, candidate RunRecord) ReproductionConclusion {
	cmp := CompareRuns(baseline, candidate)
	conclusion := ReproductionConclusion{
		SchemaVersion:  SchemaVersion,
		BaselineRunID:  baseline.RunID,
		CandidateRunID: candidate.RunID,
		ExactMatch:     cmp.ExactMatch,
		Comparison:     &cmp,
		GeneratedAt:    time.Now().UTC(),
	}

	missing := environmentMissing(baseline.Environment, candidate.Environment)
	if len(missing) > 0 {
		conclusion.Partial = true
		conclusion.MissingEnvironmentFields = missing
		conclusion.Conclusion = ConclusionPartial
		if candidate.Status != StatusSuccess {
			conclusion.FailureBasis = candidate.Failure
		} else if baseline.Status != StatusSuccess {
			conclusion.FailureBasis = baseline.Failure
		}
		conclusion.Reasons = []string{
			"environment description is incomplete; exact outputs cannot be upgraded to full reproduction",
		}
		return conclusion
	}

	switch {
	case !cmp.SameExperiment:
		conclusion.Conclusion = ConclusionNotRepro
		conclusion.Reasons = append(conclusion.Reasons, "experiment id differs")
	case baseline.Status != StatusSuccess:
		conclusion.Conclusion = ConclusionNotRepro
		conclusion.FailureBasis = baseline.Failure
		conclusion.Reasons = append(conclusion.Reasons, "baseline run did not succeed")
	case candidate.Status != StatusSuccess:
		conclusion.Conclusion = ConclusionNotRepro
		conclusion.FailureBasis = candidate.Failure
		conclusion.Reasons = append(conclusion.Reasons, "candidate run did not succeed")
	case !cmp.SameEnvironment:
		conclusion.Conclusion = ConclusionNotRepro
		conclusion.Reasons = append(conclusion.Reasons, "environment fingerprint differs")
	case !cmp.SameSeed:
		conclusion.Conclusion = ConclusionNotRepro
		conclusion.Reasons = append(conclusion.Reasons, "random seed differs")
	case !cmp.SameParameters:
		conclusion.Conclusion = ConclusionNotRepro
		conclusion.Reasons = append(conclusion.Reasons, "experiment parameters differ")
	case !cmp.ExactMatch:
		conclusion.Conclusion = ConclusionNotRepro
		conclusion.FailureBasis = mismatchBasis(candidate, cmp)
		conclusion.Reasons = append(conclusion.Reasons, "metrics, exceptions, or artifact hashes differ; close values are not accepted as reproduction")
	default:
		conclusion.Conclusion = ConclusionReproduced
	}
	return conclusion
}

func environmentMissing(a, b Environment) []string {
	seen := map[string]struct{}{}
	for _, field := range append(a.MissingFields(), b.MissingFields()...) {
		seen[field] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for field := range seen {
		out = append(out, field)
	}
	sort.Strings(out)
	return out
}

func mismatchBasis(candidate RunRecord, cmp Comparison) *FailureBasis {
	message := "candidate output does not exactly match baseline"
	var changed []string
	for _, diff := range cmp.Metrics {
		if diff.Status != "match" {
			changed = append(changed, "metric:"+diff.Name)
		}
	}
	for _, diff := range cmp.Exceptions {
		if diff.Status != "match" {
			changed = append(changed, "exception:"+diff.Key)
		}
	}
	for _, diff := range cmp.Artifacts {
		if diff.Status != "match" {
			changed = append(changed, "artifact:"+diff.Name)
		}
	}
	if len(changed) > 0 {
		message = fmt.Sprintf("%s (%s)", message, changed[0])
	}
	return &FailureBasis{
		Code:       "output_mismatch",
		Message:    message,
		Exceptions: cloneExceptions(candidate.Exceptions),
		Metrics:    cloneFloatMap(candidate.Metrics),
	}
}
