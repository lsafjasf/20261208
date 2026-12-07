package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"outlierreview/internal/domain"
)

const stateFileName = "review-state.json"

var ErrNotFound = errors.New("state file not found")

// Store owns the on-disk JSON working set. Reads and writes stay confined to
// one directory via os.Root (Go 1.24), and saves are atomic temp+rename.
type Store struct {
	dir string
}

func New(dir string) *Store {
	return &Store{dir: dir}
}

// Load reads the persisted state. A missing file yields ErrNotFound so callers
// can initialize a fresh round instead of treating it as corruption.
func (s *Store) Load() (*domain.State, error) {
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("open state dir: %w", err)
	}
	defer root.Close()

	f, err := root.Open(stateFileName)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("open state: %w", err)
	}
	defer f.Close()

	state := domain.NewState()
	dec := json.NewDecoder(f)
	if err := dec.Decode(state); err != nil {
		return nil, fmt.Errorf("decode state: %w", err)
	}
	return state, nil
}

// Save writes state through a temp file and renames it into place, so a crash
// never leaves a half-written JSON document.
func (s *Store) Save(state *domain.State) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}

	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return fmt.Errorf("open state dir: %w", err)
	}
	defer root.Close()

	tmpName := ".review-state-" + strconv.FormatInt(time.Now().UnixNano(), 10) + ".tmp"
	tmp, err := root.OpenFile(tmpName, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create temp state: %w", err)
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		os.Remove(filepath.Join(s.dir, tmpName))
		return fmt.Errorf("write state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(filepath.Join(s.dir, tmpName))
		return fmt.Errorf("close state: %w", err)
	}
	tmpPath := filepath.Join(s.dir, tmpName)
	finalPath := filepath.Join(s.dir, stateFileName)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("commit state: %w", err)
	}
	return nil
}

// Path reports where the state file lives.
func (s *Store) Path() string {
	return s.dir + string(os.PathSeparator) + stateFileName
}
