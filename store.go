package experimentledger

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Store struct {
	Root string
}

func NewStore(root string) (*Store, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, errors.New("evidence root is empty")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	return &Store{Root: abs}, nil
}

func (s *Store) SaveRun(rec RunRecord) (string, error) {
	if err := validateRunRecord(rec); err != nil {
		return "", err
	}
	rec.Environment.Normalize()
	runDir := filepath.Join(s.Root, "runs", rec.ExperimentID, rec.RunID)
	runPath := filepath.Join(runDir, "run.json")
	rel, err := filepath.Rel(s.Root, runPath)
	if err != nil {
		return "", err
	}
	rel = filepath.ToSlash(rel)
	rec.EvidenceRelPath = rel
	if err := writeJSONExclusive(runPath, rec); err != nil {
		return "", err
	}

	switch rec.Status {
	case StatusSuccess:
		successPath := filepath.Join(s.Root, "runs", rec.ExperimentID, "success.json")
		if err := WriteJSONAtomic(successPath, rec); err != nil {
			return "", err
		}
	case StatusFailed:
		failurePath := filepath.Join(runDir, "failure.json")
		basis := FailureBasis{
			Code:       "run_failed",
			Message:    "experiment run failed",
			Exceptions: rec.Exceptions,
			Metrics:    rec.Metrics,
		}
		if rec.Failure != nil {
			basis = *rec.Failure
		}
		failure := struct {
			SchemaVersion   string       `json:"schema_version"`
			RunID           string       `json:"run_id"`
			ExperimentID    string       `json:"experiment_id"`
			FailureBasis    FailureBasis `json:"failure_basis"`
			Environment     Environment  `json:"environment"`
			EvidenceRelPath string       `json:"evidence_rel_path"`
		}{
			SchemaVersion:   SchemaVersion,
			RunID:           rec.RunID,
			ExperimentID:    rec.ExperimentID,
			FailureBasis:    basis,
			Environment:     rec.Environment,
			EvidenceRelPath: rel,
		}
		if err := WriteJSONAtomic(failurePath, failure); err != nil {
			return "", err
		}
	default:
		return "", fmt.Errorf("unsupported run status %q", rec.Status)
	}
	return rel, nil
}

func (s *Store) SaveEnvironment(env Environment) (string, error) {
	env.Normalize()
	path := filepath.Join(s.Root, "environment.json")
	if err := WriteJSONAtomic(path, env); err != nil {
		return "", err
	}
	return "environment.json", nil
}

func (s *Store) SaveManifest(evidence SuiteEvidence) (string, error) {
	path := filepath.Join(s.Root, "manifest.json")
	if err := WriteJSONAtomic(path, evidence); err != nil {
		return "", err
	}
	return "manifest.json", nil
}

func (s *Store) SaveComparison(cmp Comparison) (string, error) {
	path := filepath.Join(s.Root, "comparisons", cmp.BaselineRunID+"--"+cmp.CandidateRunID+".json")
	if err := WriteJSONAtomic(path, cmp); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(s.Root, path)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

func (s *Store) SaveConclusion(conclusion ReproductionConclusion) (string, error) {
	path := filepath.Join(s.Root, "conclusions", conclusion.BaselineRunID+"--"+conclusion.CandidateRunID+".json")
	if err := WriteJSONAtomic(path, conclusion); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(s.Root, path)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

func LoadRun(path string) (RunRecord, error) {
	var rec RunRecord
	resolved, err := resolveJSONPath(path, "success.json", "run.json")
	if err != nil {
		return rec, err
	}
	if err := ReadJSON(resolved, &rec); err != nil {
		return rec, err
	}
	rec.Environment.Normalize()
	return rec, validateRunRecord(rec)
}

func WriteJSONAtomic(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	return nil
}

func ReadJSON(path string, value any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(value); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return errors.New("multiple JSON values in file")
		}
		return err
	}
	return nil
}

func writeJSONExclusive(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%w: %s", ErrEvidenceExists, path)
		}
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func resolveJSONPath(path string, preferred ...string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return path, nil
	}
	for _, name := range preferred {
		candidate := filepath.Join(path, name)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("directory %s does not contain %s", path, strings.Join(preferred, " or "))
}

func validateRunRecord(rec RunRecord) error {
	if rec.SchemaVersion != "" && rec.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported schema version %q", rec.SchemaVersion)
	}
	if rec.RunID == "" {
		return errors.New("run id is empty")
	}
	if rec.ExperimentID == "" {
		return errors.New("experiment id is empty")
	}
	if strings.ContainsAny(rec.RunID, `/\`) || strings.Contains(rec.RunID, "..") {
		return fmt.Errorf("run id %q is not path-safe", rec.RunID)
	}
	if strings.ContainsAny(rec.ExperimentID, `/\`) || strings.Contains(rec.ExperimentID, "..") {
		return fmt.Errorf("experiment id %q is not path-safe", rec.ExperimentID)
	}
	if rec.Status != StatusSuccess && rec.Status != StatusFailed {
		return fmt.Errorf("unsupported run status %q", rec.Status)
	}
	return nil
}
