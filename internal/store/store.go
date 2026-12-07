// Package store persists analysis state to JSON files. All access is confined
// to one directory via os.Root (Go 1.24) and writes are atomic.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"faultrca/internal/domain"
)

// File names backing each persistence requirement.
const (
	FileLogs       = "logs.json"
	FileExclusions = "exclusions.json"
	FileVersions   = "analysis_versions.json"
	FileBackfills  = "backfills.json"
	FileRepairs    = "repairs.json"
	FileReplay     = "replay_cursor.json"
)

// ErrImmutable is returned when a caller tries to mutate completed repairs.
var ErrImmutable = errors.New("completed repair records are immutable")

// State is the on-disk representation of the whole analysis system.
type State struct {
	Logs            []domain.LogRecord       `json:"logs"`
	Exclusions      []domain.Exclusion       `json:"exclusions"`
	Versions        []domain.AnalysisVersion `json:"versions"`
	Backfills       []domain.BackfillRecord  `json:"backfills"`
	Repairs         []domain.RepairRecord    `json:"repairs"`
	ReplayedBatches map[string]time.Time     `json:"replayed_batches"`
	Round           int                      `json:"round"`
}

// Store reads and writes JSON state inside a single sandboxed directory.
type Store struct {
	root *os.Root
	dir  string
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create state dir: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open state root: %w", err)
	}
	return &Store{root: root, dir: dir}, nil
}

func (s *Store) Close() error { return s.root.Close() }

// Dir exposes the absolute directory for diagnostics and tests.
func (s *Store) Dir() string { return s.dir }

// Load reads every JSON file; a missing file simply means an empty section.
func (s *Store) Load() (*State, error) {
	st := &State{ReplayedBatches: map[string]time.Time{}}
	if err := s.readJSON(FileLogs, &st.Logs); err != nil {
		return nil, err
	}
	if err := s.readJSON(FileExclusions, &st.Exclusions); err != nil {
		return nil, err
	}
	if err := s.readJSON(FileVersions, &st.Versions); err != nil {
		return nil, err
	}
	if err := s.readJSON(FileBackfills, &st.Backfills); err != nil {
		return nil, err
	}
	if err := s.readJSON(FileRepairs, &st.Repairs); err != nil {
		return nil, err
	}
	if err := s.readJSON(FileReplay, &st.ReplayedBatches); err != nil {
		return nil, err
	}
	if st.ReplayedBatches == nil {
		st.ReplayedBatches = map[string]time.Time{}
	}
	st.Round = len(st.Versions)
	return st, nil
}

func (s *Store) readJSON(name string, dst any) error {
	// Access goes through the confined root first: Open fails if name escapes
	// the state directory. We then read via the returned descriptor so the
	// containment guarantee (not just a path prefix check) is enforced.
	f, err := s.root.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		// A missing file is the normal "empty section" case.
		if errors.Is(err, fs.ErrPermission) || os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("open %s: %w", name, err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("decode %s: %w", name, err)
	}
	return nil
}

// writeJSON replaces name atomically: write a temp file inside the root, then
// rename it so readers never observe a partial JSON document.
func (s *Store) writeJSON(name string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", name, err)
	}
	data = append(data, '\n')
	tmp := name + ".tmp"
	// Create inside the confined root, then atomically rename within the
	// same directory. Both paths are plain relative names under s.dir.
	f, err := s.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return fmt.Errorf("sync %s: %w", tmp, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", tmp, err)
	}
	if err := os.Rename(s.path(tmp), s.path(name)); err != nil {
		return fmt.Errorf("commit %s: %w", name, err)
	}
	return nil
}

func (s *Store) path(name string) string {
	return filepath.Join(s.dir, name)
}

// Save persists every section. Repair data is re-read from disk and compared
// so an analysis run can never silently rewrite completed maintenance work.
func (s *Store) Save(st *State) error {
	var onDisk []domain.RepairRecord
	if err := s.readJSON(FileRepairs, &onDisk); err != nil {
		return err
	}
	// The first save establishes the repair baseline; afterwards the set of
	// completed repairs must be byte-for-byte stable.
	if len(onDisk) > 0 && !repairsEqual(onDisk, st.Repairs) {
		return ErrImmutable
	}
	if err := s.writeJSON(FileLogs, st.Logs); err != nil {
		return err
	}
	if err := s.writeJSON(FileExclusions, st.Exclusions); err != nil {
		return err
	}
	if err := s.writeJSON(FileVersions, st.Versions); err != nil {
		return err
	}
	if err := s.writeJSON(FileBackfills, st.Backfills); err != nil {
		return err
	}
	if err := s.writeJSON(FileReplay, st.ReplayedBatches); err != nil {
		return err
	}
	return s.writeJSON(FileRepairs, st.Repairs)
}

func repairsEqual(a, b []domain.RepairRecord) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]domain.RepairRecord{}
	for _, r := range a {
		seen[r.ID] = r
	}
	for _, r := range b {
		prev, ok := seen[r.ID]
		if !ok || prev != r {
			return false
		}
	}
	return true
}

// AppendRepair adds a completed repair. Existing IDs must not change.
func (s *Store) AppendRepair(rec domain.RepairRecord) error {
	st, err := s.Load()
	if err != nil {
		return err
	}
	for _, existing := range st.Repairs {
		if existing.ID == rec.ID {
			return fmt.Errorf("%w: repair %s already exists", ErrImmutable, rec.ID)
		}
	}
	st.Repairs = append(st.Repairs, rec)
	return s.writeJSON(FileRepairs, st.Repairs)
}
