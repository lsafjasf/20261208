package experimentledger

import (
	"fmt"
	"sort"
	"time"
)

func CompareRuns(baseline, candidate RunRecord) Comparison {
	cmp := Comparison{
		SchemaVersion:   SchemaVersion,
		BaselineRunID:   baseline.RunID,
		CandidateRunID:  candidate.RunID,
		SameExperiment:  baseline.ExperimentID == candidate.ExperimentID,
		SameSeed:        baseline.Seed == candidate.Seed,
		SameEnvironment: sameEnvironment(baseline.Environment, candidate.Environment),
		SameParameters:  sameFloatMap(baseline.Parameters, candidate.Parameters),
		Metrics:         compareMetrics(baseline.Metrics, candidate.Metrics),
		Exceptions:      compareExceptions(baseline.Exceptions, candidate.Exceptions),
		Artifacts:       compareArtifacts(baseline.Artifacts, candidate.Artifacts),
		FailureBasis:    compareFailureBasis(baseline.Failure, candidate.Failure),
		GeneratedAt:     time.Now().UTC(),
	}

	exact := cmp.SameExperiment && baseline.Status == candidate.Status && cmp.FailureBasis.Equal
	for _, diff := range cmp.Metrics {
		exact = exact && diff.Status == "match"
	}
	for _, diff := range cmp.Exceptions {
		exact = exact && diff.Status == "match"
	}
	for _, diff := range cmp.Artifacts {
		exact = exact && diff.Status == "match"
	}
	cmp.ExactMatch = exact
	cmp.Attribution, cmp.Reasons = attribution(baseline, candidate, cmp)
	return cmp
}

func compareMetrics(a, b map[string]float64) []MetricDiff {
	keys := unionFloatKeys(a, b)
	diffs := make([]MetricDiff, 0, len(keys))
	for _, key := range keys {
		av, aok := a[key]
		bv, bok := b[key]
		status := "match"
		switch {
		case !aok:
			status = "missing_baseline"
		case !bok:
			status = "missing_candidate"
		case av != bv:
			status = "different"
		}
		diffs = append(diffs, MetricDiff{
			Name:      key,
			Baseline:  av,
			Candidate: bv,
			Equal:     status == "match",
			Delta:     bv - av,
			Status:    status,
		})
	}
	return diffs
}

func compareExceptions(a, b []Exception) []ExceptionDiff {
	aSet := exceptionSet(a)
	bSet := exceptionSet(b)
	keys := make([]string, 0, len(aSet)+len(bSet))
	for key := range aSet {
		keys = append(keys, key)
	}
	for key := range bSet {
		if _, ok := aSet[key]; !ok {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	diffs := make([]ExceptionDiff, 0, len(keys))
	for _, key := range keys {
		_, aok := aSet[key]
		_, bok := bSet[key]
		status := "match"
		switch {
		case !aok:
			status = "missing_baseline"
		case !bok:
			status = "missing_candidate"
		}
		diffs = append(diffs, ExceptionDiff{
			Key:       exceptionLabel(aSet, bSet, key),
			Baseline:  aok,
			Candidate: bok,
			Status:    status,
		})
	}
	return diffs
}

func compareArtifacts(a, b []Artifact) []ArtifactDiff {
	aSet := artifactSet(a)
	bSet := artifactSet(b)
	keys := make([]string, 0, len(aSet)+len(bSet))
	for key := range aSet {
		keys = append(keys, key)
	}
	for key := range bSet {
		if _, ok := aSet[key]; !ok {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	diffs := make([]ArtifactDiff, 0, len(keys))
	for _, key := range keys {
		av, aok := aSet[key]
		bv, bok := bSet[key]
		status := "match"
		switch {
		case !aok:
			status = "missing_baseline"
		case !bok:
			status = "missing_candidate"
		case av != bv:
			status = "different"
		}
		diffs = append(diffs, ArtifactDiff{
			Name:      key,
			Baseline:  av,
			Candidate: bv,
			Status:    status,
		})
	}
	return diffs
}

func attribution(baseline, candidate RunRecord, cmp Comparison) (string, []string) {
	if cmp.ExactMatch {
		return "none", nil
	}
	var reasons []string
	if !cmp.SameExperiment {
		reasons = append(reasons, fmt.Sprintf("experiment id differs (%s vs %s)", baseline.ExperimentID, candidate.ExperimentID))
	}
	if !cmp.SameSeed {
		reasons = append(reasons, fmt.Sprintf("random seed differs (%d vs %d)", baseline.Seed, candidate.Seed))
	}
	if !cmp.SameEnvironment {
		reasons = append(reasons, "environment fingerprint differs")
	}
	if !cmp.SameParameters {
		reasons = append(reasons, "parameters differ")
	}
	if baseline.Status != candidate.Status {
		reasons = append(reasons, fmt.Sprintf("run status differs (%s vs %s)", baseline.Status, candidate.Status))
	}
	if !cmp.FailureBasis.Equal {
		reasons = append(reasons, "failure basis differs")
	}
	if !cmp.SameExperiment {
		return "different_experiment", reasons
	}
	if !cmp.SameSeed || !cmp.SameEnvironment {
		return "seed_or_environment", reasons
	}
	if !cmp.SameParameters {
		return "parameters_possible", reasons
	}
	reasons = append(reasons, "outputs differ despite matching seed, environment, and parameters")
	return "unexplained", reasons
}

func compareFailureBasis(a, b *FailureBasis) *FailureBasisDiff {
	diff := &FailureBasisDiff{Baseline: a, Candidate: b}
	if a == nil && b == nil {
		diff.Equal = true
		return diff
	}
	if a == nil || b == nil {
		return diff
	}
	ab, _ := CanonicalJSON(a)
	bb, _ := CanonicalJSON(b)
	diff.Equal = string(ab) == string(bb)
	return diff
}

func sameEnvironment(a, b Environment) bool {
	a.Normalize()
	b.Normalize()
	return a.Fingerprint == b.Fingerprint
}

func sameFloatMap(a, b map[string]float64) bool {
	if len(a) != len(b) {
		return false
	}
	for k, av := range a {
		bv, ok := b[k]
		if !ok || av != bv {
			return false
		}
	}
	return true
}

func unionFloatKeys(a, b map[string]float64) []string {
	keys := make([]string, 0, len(a)+len(b))
	for key := range a {
		keys = append(keys, key)
	}
	for key := range b {
		if _, ok := a[key]; !ok {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

func exceptionSet(in []Exception) map[string]Exception {
	out := make(map[string]Exception, len(in))
	for _, exception := range canonicalExceptions(in) {
		out[exceptionKey(exception)] = exception
	}
	return out
}

func exceptionLabel(a, b map[string]Exception, key string) string {
	if exception, ok := a[key]; ok {
		return exception.Code + ": " + exception.Message
	}
	if exception, ok := b[key]; ok {
		return exception.Code + ": " + exception.Message
	}
	return key
}

func artifactSet(in []Artifact) map[string]string {
	out := make(map[string]string, len(in))
	for _, artifact := range in {
		out[artifact.Name] = artifact.SHA256
	}
	return out
}
