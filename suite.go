package experimentledger

import (
	"errors"
	"fmt"
	"time"
)

type SuiteEvidence struct {
	SchemaVersion       string       `json:"schema_version"`
	Suite               string       `json:"suite,omitempty"`
	StartedAt           time.Time    `json:"started_at"`
	FinishedAt          time.Time    `json:"finished_at"`
	Environment         Environment  `json:"environment"`
	Experiments         []Experiment `json:"experiments"`
	Runs                []RunRecord  `json:"runs"`
	SuccessCount        int          `json:"success_count"`
	FailureCount        int          `json:"failure_count"`
	EnvironmentComplete bool         `json:"environment_complete"`
}

func RunManifest(manifest Manifest, store *Store, runner Runner) (SuiteEvidence, error) {
	if err := validateManifest(manifest); err != nil {
		return SuiteEvidence{}, err
	}
	if store == nil {
		return SuiteEvidence{}, errors.New("store is required")
	}
	if runner == nil {
		return SuiteEvidence{}, errors.New("runner is required")
	}
	if manifest.SchemaVersion == "" {
		manifest.SchemaVersion = SchemaVersion
	}
	if manifest.SchemaVersion != SchemaVersion {
		return SuiteEvidence{}, fmt.Errorf("unsupported schema version %q", manifest.SchemaVersion)
	}
	if manifest.CreatedAt.IsZero() {
		manifest.CreatedAt = time.Now().UTC()
	}
	manifest.Environment = WithRuntimeDefaults(manifest.Environment)
	if _, err := store.SaveEnvironment(manifest.Environment); err != nil {
		return SuiteEvidence{}, err
	}

	evidence := SuiteEvidence{
		SchemaVersion:       SchemaVersion,
		Suite:               manifest.Suite,
		StartedAt:           time.Now().UTC(),
		Environment:         manifest.Environment,
		Experiments:         append([]Experiment(nil), manifest.Experiments...),
		EnvironmentComplete: manifest.Environment.Complete(),
	}
	for _, exp := range manifest.Experiments {
		rec := runner.Run(manifest.Suite, exp, manifest.Environment)
		rel, err := store.SaveRun(rec)
		if err != nil {
			return SuiteEvidence{}, fmt.Errorf("save experiment %s: %w", exp.ID, err)
		}
		rec.EvidenceRelPath = rel
		evidence.Runs = append(evidence.Runs, rec)
		if rec.Status == StatusSuccess {
			evidence.SuccessCount++
		} else {
			evidence.FailureCount++
		}
	}
	evidence.FinishedAt = time.Now().UTC()
	if _, err := store.SaveManifest(evidence); err != nil {
		return SuiteEvidence{}, err
	}
	return evidence, nil
}
