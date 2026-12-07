package store

import (
	"os"
	"path/filepath"

	"snapstudy/internal/domain"
)

func (s *Store) snapshotDir(id string) string {
	return filepath.Join(s.root, "snapshots", id)
}

// SaveSnapshot writes the snapshot manifest and stores the already
// frozen slice bytes alongside it, returning the manifest hash.
func (s *Store) SaveSnapshot(snap *domain.Snapshot, frozen map[string][]byte) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.snapshotDir(snap.ID)
	if err := os.MkdirAll(filepath.Join(dir, "slices"), 0o755); err != nil {
		return "", err
	}
	for sliceID, b := range frozen {
		path := filepath.Join(dir, "slices", sliceID+".json")
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, b, 0o644); err != nil {
			return "", err
		}
		if err := os.Rename(tmp, path); err != nil {
			return "", err
		}
	}
	manifest := filepath.Join(dir, "snapshot.json")
	if err := writeJSONAtomic(manifest, snap); err != nil {
		return "", err
	}
	return HashFile(manifest)
}

// LoadSnapshot reads a snapshot manifest.
func (s *Store) LoadSnapshot(id string) (*domain.Snapshot, error) {
	var snap domain.Snapshot
	if err := readJSON(filepath.Join(s.snapshotDir(id), "snapshot.json"), &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

// LoadFrozenSlice reads a slice exactly as it was when snapshotted.
func (s *Store) LoadFrozenSlice(snapshotID, sliceID string) (*domain.Slice, error) {
	var sl domain.Slice
	path := filepath.Join(s.snapshotDir(snapshotID), "slices", sliceID+".json")
	if err := readJSON(path, &sl); err != nil {
		return nil, err
	}
	return &sl, nil
}
