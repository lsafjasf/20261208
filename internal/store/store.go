package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

var ErrNotFound = errors.New("not found")

// Index keeps sequence counters and lineage references. All report
// versions and claim ancestry are discoverable from this single file.
type Index struct {
	Seq            map[string]int      `json:"seq"`
	ReportVersions []string            `json:"reportVersions"`
	MetricClaims   map[string][]string `json:"metricClaims"`
	LatestReport   string              `json:"latestReport,omitempty"`
}

// Store is a JSON-file backed repository. Each entity is one file;
// writes are atomic via temp-file + rename.
type Store struct {
	root string
	mu   sync.Mutex
	idx  Index
}

func New(root string) (*Store, error) {
	dirs := []string{
		filepath.Join(root, "slices"),
		filepath.Join(root, "snapshots"),
		filepath.Join(root, "claims"),
		filepath.Join(root, "reports"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	s := &Store{root: root, idx: Index{Seq: map[string]int{}, MetricClaims: map[string][]string{}}}
	if err := s.loadIndex(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Root() string { return s.root }

func (s *Store) indexPath() string { return filepath.Join(s.root, "index.json") }

func (s *Store) loadIndex() error {
	b, err := os.ReadFile(s.indexPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, &s.idx)
}

// NextID returns a stable, human-readable identifier like "claim-3".
func (s *Store) NextID(kind string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idx.Seq == nil {
		s.idx.Seq = map[string]int{}
	}
	s.idx.Seq[kind]++
	id := fmt.Sprintf("%s-%d", kind, s.idx.Seq[kind])
	if err := s.persistIndexLocked(); err != nil {
		return "", err
	}
	return id, nil
}

func (s *Store) persistIndexLocked() error {
	return writeJSONAtomic(s.indexPath(), s.idx)
}

// HashFile returns the hex SHA256 of a stored JSON entity.
func HashFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func writeJSONAtomic(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
