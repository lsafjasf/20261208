// Package ledger persists coordinate documents, revision sequences, and
// immutable summary versions as indented JSON files.
package ledger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func EnsureDir(dir string) error {
	return os.MkdirAll(dir, 0o755)
}

// WriteJSON atomically replaces path. Callers use unique version filenames for
// summaries; the atomic rename only protects against partial writes.
func WriteJSON(path string, value any) error {
	if err := EnsureDir(filepath.Dir(path)); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", path, err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp for %s: %w", path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp for %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp for %s: %w", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

func ReadJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

// WriteNewFile refuses to overwrite an existing artifact. This is the
// filesystem-level guard for immutable original coordinates and versions.
func WriteNewFile(path string, value any) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("ledger: refusing to overwrite existing immutable file %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}
	return WriteJSON(path, value)
}
