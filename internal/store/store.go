package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"contribution/internal/domain"
)

var ErrNotFound = errors.New("workspace file not found")

func Load(path string) (*domain.Workspace, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, path)
		}
		return nil, fmt.Errorf("read workspace: %w", err)
	}

	var workspace domain.Workspace
	if err := json.Unmarshal(data, &workspace); err != nil {
		return nil, fmt.Errorf("decode workspace JSON: %w", err)
	}
	if workspace.SchemaVersion != domain.SchemaVersion {
		return nil, fmt.Errorf("unsupported schema version %d", workspace.SchemaVersion)
	}
	return &workspace, nil
}

func Save(path string, workspace *domain.Workspace) error {
	workspace.SchemaVersion = domain.SchemaVersion
	data, err := json.MarshalIndent(workspace, "", "  ")
	if err != nil {
		return fmt.Errorf("encode workspace JSON: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create workspace directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".workspace-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary workspace: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary workspace: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temporary workspace: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary workspace: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace workspace: %w", err)
	}
	return nil
}
