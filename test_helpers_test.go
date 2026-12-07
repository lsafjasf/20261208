package experimentledger

import "testing"

func testEnvironment(t *testing.T, deps, inputs map[string]string) Environment {
	t.Helper()
	env := Environment{
		Dependencies:   deps,
		ExternalInputs: inputs,
		GoVersion:      "go1.24.0",
		GOOS:           "linux",
		GOARCH:         "amd64",
	}
	env.Normalize()
	return env
}

func testRun(id string, seed int64, params, metrics map[string]float64, env Environment, status RunStatus) RunRecord {
	rec := RunRecord{
		SchemaVersion: SchemaVersion,
		RunID:         id,
		ExperimentID:  "exp",
		Seed:          seed,
		Parameters:    cloneFloatMap(params),
		Environment:   env,
		Status:        status,
		Metrics:       cloneFloatMap(metrics),
		Artifacts: []Artifact{{
			Name:      "result.json",
			SHA256:    "abc",
			SizeBytes: 3,
		}},
	}
	if status == StatusFailed {
		rec.Failure = &FailureBasis{Code: "test_failure", Message: "failed"}
	}
	return rec
}
