package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"snapstudy/internal/domain"
)

func (s *Store) slicePath(id string) string  { return filepath.Join(s.root, "slices", id+".json") }
func (s *Store) claimPath(id string) string  { return filepath.Join(s.root, "claims", id+".json") }
func (s *Store) reportPath(id string) string { return filepath.Join(s.root, "reports", id+".json") }

// SaveSlice writes one slice file and returns its content hash.
func (s *Store) SaveSlice(sl *domain.Slice) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.slicePath(sl.ID)
	if err := writeJSONAtomic(path, sl); err != nil {
		return "", err
	}
	return HashFile(path)
}

// LoadSlice reads a slice by ID.
func (s *Store) LoadSlice(id string) (*domain.Slice, error) {
	var sl domain.Slice
	if err := readJSON(s.slicePath(id), &sl); err != nil {
		return nil, err
	}
	return &sl, nil
}

// ListSlices returns all live and withdrawn slices, ordered by ID.
func (s *Store) ListSlices() ([]*domain.Slice, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, "slices"))
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Slice, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		var sl domain.Slice
		if err := readJSON(filepath.Join(s.root, "slices", e.Name()), &sl); err != nil {
			return nil, err
		}
		out = append(out, &sl)
	}
	return out, nil
}

// SaveClaim writes an immutable claim file and indexes it by metric.
func (s *Store) SaveClaim(c *domain.Claim) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeJSONAtomic(s.claimPath(c.ID), c); err != nil {
		return err
	}
	s.idx.MetricClaims[c.Metric] = append(s.idx.MetricClaims[c.Metric], c.ID)
	return s.persistIndexLocked()
}

// UpdateClaim rewrites an existing claim file without touching lineage
// indexes (used for status transitions such as invalidation).
func (s *Store) UpdateClaim(c *domain.Claim) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSONAtomic(s.claimPath(c.ID), c)
}

func (s *Store) LoadClaim(id string) (*domain.Claim, error) {
	var c domain.Claim
	if err := readJSON(s.claimPath(id), &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// SaveReport writes a new report version and records lineage.
func (s *Store) SaveReport(r *domain.Report) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeJSONAtomic(s.reportPath(r.ID), r); err != nil {
		return err
	}
	s.idx.ReportVersions = append(s.idx.ReportVersions, r.ID)
	s.idx.LatestReport = r.ID
	return s.persistIndexLocked()
}

func (s *Store) LoadReport(id string) (*domain.Report, error) {
	var r domain.Report
	if err := readJSON(s.reportPath(id), &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// ReportHistory returns every report version ID, oldest first.
func (s *Store) ReportHistory() []string {
	out := make([]string, len(s.idx.ReportVersions))
	copy(out, s.idx.ReportVersions)
	return out
}

// ClaimsForMetric returns claim IDs ever created for a metric.
func (s *Store) ClaimsForMetric(metric string) []string {
	out := make([]string, len(s.idx.MetricClaims[metric]))
	copy(out, s.idx.MetricClaims[metric])
	return out
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
