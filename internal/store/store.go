package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"policyreview/internal/model"
)

const (
	WorkspaceFile    = "policy_review.json"
	SupplementalFile = "supplemental_evidence.json"
	PermissionsFile  = "control_permissions.json"
	DrillFile        = "policy_review_drill.json"
)

type Bundle struct {
	Workspace     *model.Workspace
	Permissions   *model.PermissionDocument
	Supplementals *model.SupplementalDocument
}

type Store struct {
	dir string
}

func New(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) Dir() string {
	return s.dir
}

func (s *Store) WorkspacePath() string {
	return filepath.Join(s.dir, WorkspaceFile)
}

func (s *Store) SupplementalPath() string {
	return filepath.Join(s.dir, SupplementalFile)
}

func (s *Store) PermissionsPath() string {
	return filepath.Join(s.dir, PermissionsFile)
}

func (s *Store) DrillPath() string {
	return filepath.Join(s.dir, DrillFile)
}

func (s *Store) Load() (*Bundle, error) {
	workspace := &model.Workspace{}
	if err := readJSON(s.WorkspacePath(), workspace); err != nil {
		return nil, err
	}
	permissions := &model.PermissionDocument{}
	if err := readJSON(s.PermissionsPath(), permissions); err != nil {
		return nil, err
	}
	supplementals := &model.SupplementalDocument{
		SchemaVersion: model.SchemaVersion,
		PolicyID:      workspace.PolicyID,
		Results:       []model.SupplementalResult{},
	}
	if err := readJSON(s.SupplementalPath(), supplementals); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return &Bundle{
		Workspace:     workspace,
		Permissions:   permissions,
		Supplementals: supplementals,
	}, nil
}

func (s *Store) Save(bundle *Bundle) error {
	if bundle == nil || bundle.Workspace == nil || bundle.Permissions == nil || bundle.Supplementals == nil {
		return fmt.Errorf("incomplete bundle")
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	if err := writeJSON(s.WorkspacePath(), bundle.Workspace); err != nil {
		return err
	}
	if err := writeJSON(s.SupplementalPath(), bundle.Supplementals); err != nil {
		return err
	}
	if err := writeJSON(s.PermissionsPath(), bundle.Permissions); err != nil {
		return err
	}
	return nil
}

func (s *Store) SaveDrill(report any) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	return writeJSON(s.DrillPath(), report)
}

func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}
	data = append(data, '\n')
	temporary, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Chmod(temporaryName, 0o644); err != nil {
		return err
	}
	return os.Rename(temporaryName, path)
}
