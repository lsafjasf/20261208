package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"peerreview/internal/domain"
)

const (
	stateFile           = "state.json"
	transferAnchorsFile = "transfer_anchors.json"
	expiryDecisionsFile = "expiry_decisions.json"
	scoreHistoryFile    = "score_history.json"
	identityAnchorsFile = "identity_anchors.json"
)

// Store owns the authoritative state plus deterministic audit views. The
// audit views are always regenerated from the same state in one Save call.
type Store struct {
	dir string
	mu  sync.Mutex
}

func New(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) StatePath() string {
	return filepath.Join(s.dir, stateFile)
}

func (s *Store) TransferAnchorsPath() string {
	return filepath.Join(s.dir, transferAnchorsFile)
}

func (s *Store) ExpiryDecisionsPath() string {
	return filepath.Join(s.dir, expiryDecisionsFile)
}

func (s *Store) ScoreHistoryPath() string {
	return filepath.Join(s.dir, scoreHistoryFile)
}

func (s *Store) IdentityAnchorsPath() string {
	return filepath.Join(s.dir, identityAnchorsFile)
}

func (s *Store) Exists() bool {
	_, err := os.Stat(s.StatePath())
	return err == nil
}

func (s *Store) Load() (*domain.State, error) {
	data, err := os.ReadFile(s.StatePath())
	if err != nil {
		return nil, err
	}
	var state domain.State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("decode %s: %w", s.StatePath(), err)
	}
	normalize(&state)
	return &state, nil
}

func normalize(state *domain.State) {
	if state.Works == nil {
		state.Works = []domain.Work{}
	}
	if state.Assignments == nil {
		state.Assignments = []domain.Assignment{}
	}
	if state.Reviews == nil {
		state.Reviews = []domain.Review{}
	}
	if state.Links == nil {
		state.Links = []domain.AnonymousLink{}
	}
	if state.Transfers == nil {
		state.Transfers = []domain.Transfer{}
	}
	if state.ExpiryDecisions == nil {
		state.ExpiryDecisions = []domain.ExpiryDecision{}
	}
	if state.ScoreHistory == nil {
		state.ScoreHistory = []domain.ScoreRecord{}
	}
	if state.Events == nil {
		state.Events = []domain.Event{}
	}
}

type output struct {
	path  string
	value any
}

func (s *Store) Save(state *domain.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	normalize(state)

	outputs := []output{
		{s.TransferAnchorsPath(), transferAnchorsFrom(state)},
		{s.ExpiryDecisionsPath(), expiryDecisionsFrom(state)},
		{s.ScoreHistoryPath(), scoreHistoryFrom(state)},
		{s.IdentityAnchorsPath(), identityAnchorsFrom(state)},
		{s.StatePath(), state},
	}
	for _, item := range outputs {
		if err := writeJSONAtomic(item.path, item.value); err != nil {
			return err
		}
	}
	return syncDir(s.dir)
}

func writeJSONAtomic(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
