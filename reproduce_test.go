package experimentledger

import "testing"

func TestReproduceExactCompleteEnvironment(t *testing.T) {
	env := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	base := testRun("base", 7, map[string]float64{"x": 2}, map[string]float64{"score": 3}, env, StatusSuccess)
	cand := testRun("cand", 7, map[string]float64{"x": 2}, map[string]float64{"score": 3}, env, StatusSuccess)
	got := Reproduce(base, cand)
	if got.Conclusion != ConclusionReproduced || got.Partial {
		t.Fatalf("conclusion = %#v", got)
	}
}

func TestReproduceCloseResultIsNotReproduction(t *testing.T) {
	env := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	base := testRun("base", 7, map[string]float64{"x": 2}, map[string]float64{"score": 3}, env, StatusSuccess)
	cand := testRun("cand", 7, map[string]float64{"x": 2}, map[string]float64{"score": 3.0000000001}, env, StatusSuccess)
	got := Reproduce(base, cand)
	if got.Conclusion != ConclusionNotRepro {
		t.Fatalf("conclusion = %q, want %q", got.Conclusion, ConclusionNotRepro)
	}
	if got.FailureBasis == nil || got.FailureBasis.Code != "output_mismatch" {
		t.Fatalf("failure basis = %#v", got.FailureBasis)
	}
}

func TestReproduceIncompleteEnvironmentIsPartial(t *testing.T) {
	env := testEnvironment(t, map[string]string{"lib": "1.2.3"}, nil)
	base := testRun("base", 7, map[string]float64{"x": 2}, map[string]float64{"score": 3}, env, StatusSuccess)
	cand := testRun("cand", 7, map[string]float64{"x": 2}, map[string]float64{"score": 3}, env, StatusSuccess)
	got := Reproduce(base, cand)
	if got.Conclusion != ConclusionPartial || !got.Partial {
		t.Fatalf("conclusion = %#v", got)
	}
	if len(got.MissingEnvironmentFields) != 1 || got.MissingEnvironmentFields[0] != "external_inputs" {
		t.Fatalf("missing fields = %v", got.MissingEnvironmentFields)
	}
}

func TestReproduceDifferentEnvironmentIsNotReproduction(t *testing.T) {
	envA := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	envB := testEnvironment(t, map[string]string{"lib": "1.2.4"}, map[string]string{"fixture": "v1"})
	base := testRun("base", 7, map[string]float64{"x": 2}, map[string]float64{"score": 3}, envA, StatusSuccess)
	cand := testRun("cand", 7, map[string]float64{"x": 2}, map[string]float64{"score": 3}, envB, StatusSuccess)
	got := Reproduce(base, cand)
	if got.Conclusion != ConclusionNotRepro {
		t.Fatalf("conclusion = %q", got.Conclusion)
	}
	if got.FailureBasis != nil {
		t.Fatal("environment mismatch should not be reported as an output mismatch")
	}
}

func TestReproduceCandidateFailureUsesFailureBasis(t *testing.T) {
	env := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	base := testRun("base", 7, nil, map[string]float64{"score": 3}, env, StatusSuccess)
	cand := testRun("cand", 7, nil, map[string]float64{"score": 0}, env, StatusFailed)
	got := Reproduce(base, cand)
	if got.Conclusion != ConclusionNotRepro || got.FailureBasis == nil {
		t.Fatalf("conclusion = %#v", got)
	}
	if got.FailureBasis.Code != "test_failure" {
		t.Fatalf("failure code = %q", got.FailureBasis.Code)
	}
}

func TestReproduceDifferentExperimentIsNotReproduction(t *testing.T) {
	env := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	base := testRun("base", 7, nil, map[string]float64{"score": 3}, env, StatusSuccess)
	cand := testRun("cand", 7, nil, map[string]float64{"score": 3}, env, StatusSuccess)
	cand.ExperimentID = "other"
	got := Reproduce(base, cand)
	if got.Conclusion != ConclusionNotRepro {
		t.Fatalf("conclusion = %q", got.Conclusion)
	}
}
