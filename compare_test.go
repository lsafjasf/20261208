package experimentledger

import (
	"testing"
)

func TestCompareExactMatch(t *testing.T) {
	env := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	base := testRun("base", 7, map[string]float64{"x": 2}, map[string]float64{"score": 3.5}, env, StatusSuccess)
	cand := testRun("cand", 7, map[string]float64{"x": 2}, map[string]float64{"score": 3.5}, env, StatusSuccess)
	cmp := CompareRuns(base, cand)
	if !cmp.ExactMatch {
		t.Fatalf("expected exact match, reasons: %v", cmp.Reasons)
	}
	if cmp.Attribution != "none" {
		t.Fatalf("attribution = %q, want none", cmp.Attribution)
	}
}

func TestCompareCloseValuesAreNotEqual(t *testing.T) {
	env := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	base := testRun("base", 7, map[string]float64{"x": 2}, map[string]float64{"score": 1.0}, env, StatusSuccess)
	cand := testRun("cand", 7, map[string]float64{"x": 2}, map[string]float64{"score": 1.0000000001}, env, StatusSuccess)
	cmp := CompareRuns(base, cand)
	if cmp.ExactMatch {
		t.Fatal("close values must not compare equal")
	}
	if len(cmp.Metrics) != 1 || cmp.Metrics[0].Status != "different" || cmp.Metrics[0].Equal {
		t.Fatalf("metric diff = %#v", cmp.Metrics)
	}
	if cmp.Attribution != "unexplained" {
		t.Fatalf("attribution = %q, want unexplained", cmp.Attribution)
	}
}

func TestCompareSeedAndEnvironmentConfounders(t *testing.T) {
	envA := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	envB := testEnvironment(t, map[string]string{"lib": "1.2.4"}, map[string]string{"fixture": "v1"})
	base := testRun("base", 7, map[string]float64{"x": 2}, map[string]float64{"score": 1.0}, envA, StatusSuccess)

	seedChanged := testRun("seed", 8, map[string]float64{"x": 2}, map[string]float64{"score": 2.0}, envA, StatusSuccess)
	cmpSeed := CompareRuns(base, seedChanged)
	if cmpSeed.Attribution != "seed_or_environment" {
		t.Fatalf("seed attribution = %q", cmpSeed.Attribution)
	}
	if cmpSeed.SameSeed {
		t.Fatal("expected seed mismatch")
	}

	envChanged := testRun("env", 7, map[string]float64{"x": 2}, map[string]float64{"score": 2.0}, envB, StatusSuccess)
	cmpEnv := CompareRuns(base, envChanged)
	if cmpEnv.Attribution != "seed_or_environment" || cmpEnv.SameEnvironment {
		t.Fatalf("environment comparison = %#v", cmpEnv)
	}
}

func TestCompareParameterChange(t *testing.T) {
	env := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	base := testRun("base", 7, map[string]float64{"x": 2}, map[string]float64{"score": 1.0}, env, StatusSuccess)
	cand := testRun("cand", 7, map[string]float64{"x": 3}, map[string]float64{"score": 2.0}, env, StatusSuccess)
	cmp := CompareRuns(base, cand)
	if cmp.Attribution != "parameters_possible" {
		t.Fatalf("attribution = %q, want parameters_possible", cmp.Attribution)
	}
}

func TestCompareItemizesExceptionsAndArtifacts(t *testing.T) {
	env := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	base := testRun("base", 7, map[string]float64{"x": 2}, map[string]float64{"score": 1.0}, env, StatusSuccess)
	cand := testRun("cand", 7, map[string]float64{"x": 2}, map[string]float64{"score": 1.0}, env, StatusSuccess)
	cand.Exceptions = []Exception{{Code: "warning", Message: "out of range"}}
	cand.Artifacts[0].SHA256 = "def"
	cmp := CompareRuns(base, cand)
	if cmp.ExactMatch {
		t.Fatal("exception and artifact changes must break exact match")
	}
	if len(cmp.Exceptions) != 1 || cmp.Exceptions[0].Status != "missing_baseline" {
		t.Fatalf("exception diff = %#v", cmp.Exceptions)
	}
	if len(cmp.Artifacts) != 1 || cmp.Artifacts[0].Status != "different" {
		t.Fatalf("artifact diff = %#v", cmp.Artifacts)
	}
}

func TestCompareRequiresSameExperimentAndFailureBasis(t *testing.T) {
	env := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	base := testRun("base", 7, nil, map[string]float64{"score": 1}, env, StatusSuccess)
	cand := testRun("cand", 7, nil, map[string]float64{"score": 1}, env, StatusSuccess)
	cand.ExperimentID = "other"
	if cmp := CompareRuns(base, cand); cmp.ExactMatch || cmp.SameExperiment || cmp.Attribution != "different_experiment" {
		t.Fatalf("different experiments must not match: %#v", cmp)
	}

	baseFailed := testRun("base-fail", 7, nil, map[string]float64{"score": 1}, env, StatusFailed)
	candFailed := testRun("cand-fail", 7, nil, map[string]float64{"score": 1}, env, StatusFailed)
	candFailed.Failure = &FailureBasis{Code: "other_failure", Message: "different"}
	if cmp := CompareRuns(baseFailed, candFailed); cmp.ExactMatch || cmp.FailureBasis.Equal {
		t.Fatalf("different failure bases must not match: %#v", cmp)
	}
}
