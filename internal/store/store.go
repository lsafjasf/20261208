package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"archiveentity/internal/model"
)

var (
	ErrNoState = errors.New("archive state does not exist")
	ErrLocked  = errors.New("archive state is locked by another process")
	ErrCorrupt = errors.New("archive state is not valid JSON")
)

// FileStore keeps the entire long-term archive in one JSON document and
// replaces it atomically. A sidecar lock serializes CLI processes.
type FileStore struct {
	Path        string
	LockTimeout time.Duration
	StaleAfter  time.Duration
}

func New(path string) *FileStore {
	return &FileStore{
		Path:        path,
		LockTimeout: 5 * time.Second,
		StaleAfter:  60 * time.Second,
	}
}

func (s *FileStore) Init() (*model.State, error) {
	return s.Update(true, func(st *model.State) error { return nil })
}

// Update loads under lock, applies fn, and atomically saves the result.
// When create is false, a missing document returns ErrNoState.
func (s *FileStore) Update(create bool, fn func(*model.State) error) (*model.State, error) {
	var out *model.State
	err := s.locked(func() error {
		st, err := s.loadUnlocked()
		if err != nil {
			if !errors.Is(err, ErrNoState) || !create {
				return err
			}
			st = model.NewState(model.Now())
		}
		if err := fn(st); err != nil {
			return err
		}
		st.UpdatedAt = model.Now()
		if err := s.saveUnlocked(st); err != nil {
			return err
		}
		out = st
		return nil
	})
	return out, err
}

// Read applies fn without writing. Use only for diagnostics that must not
// alter provenance.
func (s *FileStore) Read(fn func(*model.State) error) error {
	return s.locked(func() error {
		st, err := s.loadUnlocked()
		if err != nil {
			return err
		}
		return fn(st)
	})
}

func (s *FileStore) loadUnlocked() (*model.State, error) {
	raw, err := os.ReadFile(s.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNoState
		}
		return nil, err
	}
	var st model.State
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if err := model.EnsureState(&st, model.Now()); err != nil {
		return nil, err
	}
	return &st, nil
}

func (s *FileStore) saveUnlocked(st *model.State) error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')

	if _, err := os.Stat(s.Path); err == nil {
		if err := copyFile(s.Path, s.Path+".bak"); err != nil {
			return fmt.Errorf("backup previous archive: %w", err)
		}
	}

	dir := filepath.Dir(s.Path)
	tmp, err := os.CreateTemp(dir, ".archive-*.json.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, s.Path); err != nil {
		return err
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func (s *FileStore) locked(fn func() error) error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return err
	}
	lockPath := s.Path + ".lock"
	deadline := time.Now().Add(s.LockTimeout)
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "pid=%d at=%s\n", os.Getpid(), model.Now())
			f.Close()
			defer os.Remove(lockPath)
			return fn()
		}
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		if info, statErr := os.Stat(lockPath); statErr == nil && time.Since(info.ModTime()) > s.StaleAfter {
			_ = os.Remove(lockPath)
			continue
		}
		if time.Now().After(deadline) {
			return ErrLocked
		}
		time.Sleep(25 * time.Millisecond)
	}
}
