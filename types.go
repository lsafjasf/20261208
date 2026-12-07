package experimentledger

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const SchemaVersion = "1.0"

type Manifest struct {
	SchemaVersion string       `json:"schema_version"`
	Suite         string       `json:"suite,omitempty"`
	CreatedAt     time.Time    `json:"created_at"`
	Environment   Environment  `json:"environment"`
	Experiments   []Experiment `json:"experiments"`
}

type Experiment struct {
	ID         string             `json:"id"`
	Seed       int64              `json:"seed"`
	Parameters map[string]float64 `json:"parameters,omitempty"`
	Mock       MockSpec           `json:"mock,omitempty"`
}

type MockSpec struct {
	Boundaries   map[string]float64 `json:"boundaries,omitempty"`
	Metrics      map[string]float64 `json:"metrics,omitempty"`
	Exceptions   []Exception        `json:"exceptions,omitempty"`
	Artifacts    []ArtifactSpec     `json:"artifacts,omitempty"`
	Fail         bool               `json:"fail,omitempty"`
	FailureCode  string             `json:"failure_code,omitempty"`
	FailureCause string             `json:"failure_cause,omitempty"`
}

type Exception struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
}

type ArtifactSpec struct {
	Name    string `json:"name"`
	Content string `json:"content,omitempty"`
}

type Artifact struct {
	Name      string `json:"name"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
}

type Environment struct {
	Dependencies   map[string]string `json:"dependencies"`
	ExternalInputs map[string]string `json:"external_inputs"`
	GoVersion      string            `json:"go_version,omitempty"`
	GOOS           string            `json:"goos,omitempty"`
	GOARCH         string            `json:"goarch,omitempty"`
	Fingerprint    string            `json:"fingerprint"`
	Missing        []string          `json:"missing,omitempty"`
}

type RunStatus string

const (
	StatusSuccess RunStatus = "success"
	StatusFailed  RunStatus = "failed"
)

type RunRecord struct {
	SchemaVersion   string             `json:"schema_version"`
	RunID           string             `json:"run_id"`
	Suite           string             `json:"suite,omitempty"`
	ExperimentID    string             `json:"experiment_id"`
	Seed            int64              `json:"seed"`
	Parameters      map[string]float64 `json:"parameters,omitempty"`
	Environment     Environment        `json:"environment"`
	Status          RunStatus          `json:"status"`
	Metrics         map[string]float64 `json:"metrics"`
	Exceptions      []Exception        `json:"exceptions"`
	Artifacts       []Artifact         `json:"artifacts"`
	StartedAt       time.Time          `json:"started_at"`
	FinishedAt      time.Time          `json:"finished_at"`
	Failure         *FailureBasis      `json:"failure,omitempty"`
	EvidenceRelPath string             `json:"evidence_rel_path,omitempty"`
}

type FailureBasis struct {
	Code       string             `json:"code"`
	Message    string             `json:"message"`
	Exceptions []Exception        `json:"exceptions,omitempty"`
	Metrics    map[string]float64 `json:"metrics,omitempty"`
}

type MetricDiff struct {
	Name      string  `json:"name"`
	Baseline  float64 `json:"baseline"`
	Candidate float64 `json:"candidate"`
	Equal     bool    `json:"equal"`
	Delta     float64 `json:"delta"`
	Status    string  `json:"status"`
}

type ExceptionDiff struct {
	Key       string `json:"key"`
	Baseline  bool   `json:"baseline"`
	Candidate bool   `json:"candidate"`
	Status    string `json:"status"`
}

type ArtifactDiff struct {
	Name      string `json:"name"`
	Baseline  string `json:"baseline_sha256"`
	Candidate string `json:"candidate_sha256"`
	Status    string `json:"status"`
}

type FailureBasisDiff struct {
	Equal     bool          `json:"equal"`
	Baseline  *FailureBasis `json:"baseline,omitempty"`
	Candidate *FailureBasis `json:"candidate,omitempty"`
}

type Comparison struct {
	SchemaVersion   string            `json:"schema_version"`
	BaselineRunID   string            `json:"baseline_run_id"`
	CandidateRunID  string            `json:"candidate_run_id"`
	ExactMatch      bool              `json:"exact_match"`
	SameExperiment  bool              `json:"same_experiment"`
	SameSeed        bool              `json:"same_seed"`
	SameEnvironment bool              `json:"same_environment"`
	SameParameters  bool              `json:"same_parameters"`
	Attribution     string            `json:"attribution"`
	Reasons         []string          `json:"reasons,omitempty"`
	Metrics         []MetricDiff      `json:"metrics"`
	Exceptions      []ExceptionDiff   `json:"exceptions"`
	Artifacts       []ArtifactDiff    `json:"artifacts"`
	FailureBasis    *FailureBasisDiff `json:"failure_basis,omitempty"`
	GeneratedAt     time.Time         `json:"generated_at"`
}

type ReproductionConclusion struct {
	SchemaVersion            string        `json:"schema_version"`
	BaselineRunID            string        `json:"baseline_run_id"`
	CandidateRunID           string        `json:"candidate_run_id"`
	Conclusion               string        `json:"conclusion"`
	Partial                  bool          `json:"partial"`
	ExactMatch               bool          `json:"exact_match"`
	MissingEnvironmentFields []string      `json:"missing_environment_fields,omitempty"`
	Reasons                  []string      `json:"reasons,omitempty"`
	Comparison               *Comparison   `json:"comparison,omitempty"`
	FailureBasis             *FailureBasis `json:"failure_basis,omitempty"`
	GeneratedAt              time.Time     `json:"generated_at"`
}

var ErrEvidenceExists = errors.New("evidence already exists")

func (e Environment) MissingFields() []string {
	var missing []string
	if !hasNonBlankEntries(e.Dependencies) {
		missing = append(missing, "dependencies")
	}
	if !hasNonBlankEntries(e.ExternalInputs) {
		missing = append(missing, "external_inputs")
	}
	sort.Strings(missing)
	return missing
}

func hasNonBlankEntries(m map[string]string) bool {
	for key, value := range m {
		if strings.TrimSpace(key) != "" && strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

func (e Environment) Complete() bool {
	return len(e.MissingFields()) == 0
}

func (e *Environment) Normalize() {
	if e.Dependencies == nil {
		e.Dependencies = map[string]string{}
	}
	if e.ExternalInputs == nil {
		e.ExternalInputs = map[string]string{}
	}
	e.Missing = e.MissingFields()
	e.Fingerprint = e.ComputeFingerprint()
}

func (e Environment) ComputeFingerprint() string {
	payload := struct {
		Dependencies   map[string]string `json:"dependencies"`
		ExternalInputs map[string]string `json:"external_inputs"`
		GoVersion      string            `json:"go_version"`
		GOOS           string            `json:"goos"`
		GOARCH         string            `json:"goarch"`
	}{
		Dependencies:   e.Dependencies,
		ExternalInputs: e.ExternalInputs,
		GoVersion:      e.GoVersion,
		GOOS:           e.GOOS,
		GOARCH:         e.GOARCH,
	}
	b, _ := json.Marshal(payload)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func CanonicalJSON(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var raw any
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	return json.Marshal(raw)
}

func artifactHash(content string) (string, int64) {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:]), int64(len(content))
}

func validateManifest(m Manifest) error {
	if len(m.Experiments) == 0 {
		return errors.New("manifest contains no experiments")
	}
	seen := map[string]struct{}{}
	for i, exp := range m.Experiments {
		if strings.TrimSpace(exp.ID) == "" {
			return fmt.Errorf("experiment %d has an empty id", i)
		}
		if strings.ContainsAny(exp.ID, `/\`) || strings.Contains(exp.ID, "..") {
			return fmt.Errorf("experiment id %q is not path-safe", exp.ID)
		}
		if _, ok := seen[exp.ID]; ok {
			return fmt.Errorf("duplicate experiment id %q", exp.ID)
		}
		seen[exp.ID] = struct{}{}
	}
	return nil
}
