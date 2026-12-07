// Package store persists fragments as separate JSON files.
//
// For every fragment the core metadata, machine transcription (active and
// pending), human confirmed excerpt and change notices live in distinct JSON
// files. This mirrors the rule that transcription confidence and human
// viewpoints are tracked per fragment and cannot overwrite one another.
package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"evidencechain/internal/domain"
)

// ErrNotFound is returned when an interview or fragment does not exist.
var ErrNotFound = errors.New("not found")

// JSONStore is a filesystem-backed fragment repository.
type JSONStore struct {
	root string
}

// NewJSONStore opens (and lazily creates) a store under root.
func NewJSONStore(root string) (*JSONStore, error) {
	if err := os.MkdirAll(filepath.Join(root, "interviews"), 0o755); err != nil {
		return nil, err
	}
	return &JSONStore{root: root}, nil
}

// Interview wraps the fragments belonging to one interview.
type Interview struct {
	ID          string    `json:"id"`
	Subject     string    `json:"subject"`
	CreatedAt   time.Time `json:"created_at"`
	FragmentIDs []string  `json:"fragment_ids"`
}

func (s *JSONStore) interviewDir(interviewID string) string {
	return filepath.Join(s.root, "interviews", interviewID)
}

func (s *JSONStore) fragDir(interviewID, fragmentID string) string {
	return filepath.Join(s.interviewDir(interviewID), "fragments", fragmentID)
}

// CreateInterview writes the interview index file.
func (s *JSONStore) CreateInterview(ctx context.Context, iv Interview) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := s.interviewDir(iv.ID)
	if err := os.MkdirAll(filepath.Join(dir, "fragments"), 0o755); err != nil {
		return err
	}
	return writeJSON(filepath.Join(dir, "interview.json"), iv)
}

// LoadInterview reads the interview index.
func (s *JSONStore) LoadInterview(ctx context.Context, interviewID string) (Interview, error) {
	if err := ctx.Err(); err != nil {
		return Interview{}, err
	}
	var iv Interview
	if err := readJSON(filepath.Join(s.interviewDir(interviewID), "interview.json"), &iv); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Interview{}, fmt.Errorf("interview %q: %w", interviewID, ErrNotFound)
		}
		return Interview{}, err
	}
	return iv, nil
}

// fragmentCore is the on-disk shape of fragment.json: it carries no machine
// or human payloads, which are kept in their own files.
type fragmentCore struct {
	ID          string             `json:"id"`
	InterviewID string             `json:"interview_id"`
	Span        domain.Span        `json:"span"`
	Anchor      domain.ChainAnchor `json:"anchor"`
	Status      domain.Status      `json:"status"`
}

// SaveFragment writes the fragment core and each separate payload file.
func (s *JSONStore) SaveFragment(ctx context.Context, f domain.Fragment) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := s.fragDir(f.InterviewID, f.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	core := fragmentCore{
		ID: f.ID, InterviewID: f.InterviewID, Span: f.Span,
		Anchor: f.Anchor, Status: f.Status,
	}
	if err := writeJSON(filepath.Join(dir, "fragment.json"), core); err != nil {
		return err
	}

	machineFile := filepath.Join(dir, "machine.json")
	if f.Machine == nil {
		removeIfExists(machineFile)
	} else {
		payload := machinePayload{Active: f.Machine, Pending: f.Pending}
		if err := writeJSON(machineFile, payload); err != nil {
			return err
		}
	}

	humanFile := filepath.Join(dir, "human.json")
	if f.Human == nil {
		removeIfExists(humanFile)
	} else if err := writeJSON(humanFile, f.Human); err != nil {
		return err
	}
	return nil
}

// machinePayload keeps active and pending machine records in one JSON file,
// still fully separate from the human excerpt file.
type machinePayload struct {
	Active  *domain.MachineTranscript `json:"active"`
	Pending *domain.MachineTranscript `json:"pending,omitempty"`
}

// LoadFragment reconstructs a fragment from its separate JSON files.
func (s *JSONStore) LoadFragment(ctx context.Context, interviewID, fragmentID string) (domain.Fragment, error) {
	if err := ctx.Err(); err != nil {
		return domain.Fragment{}, err
	}
	dir := s.fragDir(interviewID, fragmentID)
	var core fragmentCore
	if err := readJSON(filepath.Join(dir, "fragment.json"), &core); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return domain.Fragment{}, fmt.Errorf("fragment %q: %w", fragmentID, ErrNotFound)
		}
		return domain.Fragment{}, err
	}
	f := domain.Fragment{
		ID: core.ID, InterviewID: core.InterviewID, Span: core.Span,
		Anchor: core.Anchor, Status: core.Status,
	}

	var mp machinePayload
	if err := readJSON(filepath.Join(dir, "machine.json"), &mp); err == nil {
		f.Machine = mp.Active
		f.Pending = mp.Pending
	} else if !errors.Is(err, os.ErrNotExist) {
		return domain.Fragment{}, err
	}

	var human domain.HumanExcerpt
	if err := readJSON(filepath.Join(dir, "human.json"), &human); err == nil {
		f.Human = &human
	} else if !errors.Is(err, os.ErrNotExist) {
		return domain.Fragment{}, err
	}
	return f, nil
}

// ListFragments returns all fragments of an interview ordered by span start.
func (s *JSONStore) ListFragments(ctx context.Context, interviewID string) ([]domain.Fragment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	iv, err := s.LoadInterview(ctx, interviewID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Fragment, 0, len(iv.FragmentIDs))
	for _, id := range iv.FragmentIDs {
		f, err := s.LoadFragment(ctx, interviewID, id)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Span.StartMS < out[j].Span.StartMS })
	return out, nil
}

// AppendFragmentID records a new fragment in the interview index.
func (s *JSONStore) AppendFragmentID(ctx context.Context, interviewID, fragmentID string) error {
	iv, err := s.LoadInterview(ctx, interviewID)
	if err != nil {
		return err
	}
	if !slicesContains(iv.FragmentIDs, fragmentID) {
		iv.FragmentIDs = append(iv.FragmentIDs, fragmentID)
	}
	return writeJSON(filepath.Join(s.interviewDir(interviewID), "interview.json"), iv)
}

func slicesContains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}
