package experimentledger

import (
	"testing"
	"time"
)

func TestMockRunnerBoundaryInjection(t *testing.T) {
	env := testEnvironment(t,
		map[string]string{"lib": "1.2.3"},
		map[string]string{"fixture": "v1"},
	)
	fixed := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	runner := MockRunner{Now: func() time.Time { return fixed }}
	exp := Experiment{
		ID:         "boundary",
		Seed:       42,
		Parameters: map[string]float64{"scale": 2},
		Mock: MockSpec{Boundaries: map[string]float64{
			"lower": 0,
			"upper": 10,
		}},
	}
	rec := runner.Run("suite", exp, env)
	if got := rec.Metrics["mock.boundary.lower"]; got != 0 {
		t.Fatalf("lower boundary metric = %v, want 0", got)
	}
	if got := rec.Metrics["mock.boundary.upper"]; got != 10 {
		t.Fatalf("upper boundary metric = %v, want 10", got)
	}
	if got := rec.Metrics["mock.boundary.count"]; got != 2 {
		t.Fatalf("boundary count = %v, want 2", got)
	}
}

func TestMockRunnerSeedAndEnvironmentAffectArtifact(t *testing.T) {
	envA := testEnvironment(t,
		map[string]string{"lib": "1.2.3"},
		map[string]string{"fixture": "v1"},
	)
	envB := testEnvironment(t,
		map[string]string{"lib": "1.3.0"},
		map[string]string{"fixture": "v1"},
	)
	fixed := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	runner := MockRunner{Now: func() time.Time { return fixed }}
	base := Experiment{ID: "same", Seed: 1, Parameters: map[string]float64{"x": 1}}
	seedChanged := Experiment{ID: "same", Seed: 2, Parameters: map[string]float64{"x": 1}}

	sameEnvAgain := runner.Run("suite", base, envA)
	original := runner.Run("suite", base, envA)
	if original.Artifacts[0].SHA256 != sameEnvAgain.Artifacts[0].SHA256 {
		t.Fatal("same seed, parameters, and environment should produce the same mock artifact hash")
	}
	if runner.Run("suite", seedChanged, envA).Artifacts[0].SHA256 == original.Artifacts[0].SHA256 {
		t.Fatal("different seed should change the mock artifact hash")
	}
	if runner.Run("suite", base, envB).Artifacts[0].SHA256 == original.Artifacts[0].SHA256 {
		t.Fatal("different environment fingerprint should change the mock artifact hash")
	}
}

func TestMockRunnerFailureEvidence(t *testing.T) {
	env := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	rec := MockRunner{}.Run("suite", Experiment{
		ID:   "fails",
		Seed: 1,
		Mock: MockSpec{
			Fail:         true,
			FailureCode:  "simulation_error",
			FailureCause: "solver diverged",
		},
	}, env)
	if rec.Status != StatusFailed {
		t.Fatalf("status = %s, want failed", rec.Status)
	}
	if rec.Failure == nil || rec.Failure.Code != "simulation_error" {
		t.Fatalf("failure basis = %#v", rec.Failure)
	}
}
