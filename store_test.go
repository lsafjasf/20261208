package experimentledger

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreFailureDoesNotOverwriteSuccessEvidence(t *testing.T) {
	root := t.TempDir()
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	env := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	success := testRun("success-run", 7, map[string]float64{"x": 2}, map[string]float64{"score": 3}, env, StatusSuccess)
	if _, err := store.SaveRun(success); err != nil {
		t.Fatal(err)
	}
	successPath := filepath.Join(root, "runs", "exp", "success.json")
	before, err := os.ReadFile(successPath)
	if err != nil {
		t.Fatal(err)
	}

	failure := testRun("failure-run", 8, map[string]float64{"x": 2}, map[string]float64{"score": 4}, env, StatusFailed)
	if _, err := store.SaveRun(failure); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(successPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("failed run overwrote success evidence")
	}
	failurePath := filepath.Join(root, "runs", "exp", "failure-run", "failure.json")
	failureJSON, err := os.ReadFile(failurePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(failureJSON), `"failure_basis"`) {
		t.Fatalf("failure evidence does not contain failure basis:\n%s", failureJSON)
	}
}

func TestStoreRunEvidenceIsImmutable(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	rec := testRun("same-run", 7, nil, map[string]float64{"score": 3}, env, StatusSuccess)
	if _, err := store.SaveRun(rec); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveRun(rec); !errors.Is(err, ErrEvidenceExists) {
		t.Fatalf("second save error = %v, want ErrEvidenceExists", err)
	}
}

func TestRunManifestWritesEnvironmentAndFailureEvidence(t *testing.T) {
	root := t.TempDir()
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	env := testEnvironment(t, map[string]string{"lib": "1.2.3"}, map[string]string{"fixture": "v1"})
	manifest := Manifest{
		SchemaVersion: SchemaVersion,
		Suite:         "suite",
		Environment:   env,
		Experiments: []Experiment{
			{ID: "ok", Seed: 1},
			{ID: "bad", Seed: 1, Mock: MockSpec{Fail: true}},
		},
	}
	evidence, err := RunManifest(manifest, store, MockRunner{})
	if err != nil {
		t.Fatal(err)
	}
	if evidence.SuccessCount != 1 || evidence.FailureCount != 1 {
		t.Fatalf("success=%d failure=%d", evidence.SuccessCount, evidence.FailureCount)
	}
	if _, err := os.Stat(filepath.Join(root, "environment.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "manifest.json")); err != nil {
		t.Fatal(err)
	}
	failurePath := filepath.Join(root, "runs", "bad", evidence.Runs[1].RunID, "failure.json")
	if _, err := os.Stat(failurePath); err != nil {
		t.Fatal(err)
	}
}
