package recon

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Reconciliation pairs the write-off basis with the conclusion that
// was drawn from it, stored side by side so either can be audited
// against the other.
type Reconciliation struct {
	ID         string    `json:"id"`
	Metric     string    `json:"metric"`
	CreatedAt  time.Time `json:"created_at"`
	Basis      DiffView  `json:"basis"`      // 核销依据
	Conclusion string    `json:"conclusion"` // 历史结论
}

// Store is a JSON-file-backed repository. Reports and reconciliations
// live in two sibling files under one directory.
type Store struct {
	dir             string
	Reports         []Report         `json:"reports"`
	Reconciliations []Reconciliation `json:"reconciliations"`
}

func OpenStore(dir string) (*Store, error) {
	s := &Store{dir: dir}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	read := func(name string, v any) error {
		data, err := os.ReadFile(filepath.Join(s.dir, name))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		return json.Unmarshal(data, v)
	}
	if err := read("reports.json", s); err != nil {
		return err
	}
	return read("reconciliations.json", s)
}

// Save writes reports and reconciliations side by side: the shared
// reports.json plus a reconciliations.json holding basis and
// conclusion together.
func (s *Store) Save() error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	reports, err := json.MarshalIndent(struct {
		Reports []Report `json:"reports"`
	}{s.Reports}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(s.dir, "reports.json"), reports, 0o644); err != nil {
		return err
	}
	recs, err := json.MarshalIndent(struct {
		Reconciliations []Reconciliation `json:"reconciliations"`
	}{s.Reconciliations}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dir, "reconciliations.json"), recs, 0o644)
}

func (s *Store) Append(r Report) { s.Reports = append(s.Reports, r) }

// LatestVersion returns the highest stored version of a report ID.
func (s *Store) LatestVersion(id string) (Report, bool) {
	var latest Report
	found := false
	for _, r := range s.Reports {
		if r.ID != id {
			continue
		}
		if !found || r.Version > latest.Version {
			latest, found = r, true
		}
	}
	return latest, found
}

// Find returns the stored report matching ID and version.
func (s *Store) Find(id string, version int) (Report, bool) {
	for _, r := range s.Reports {
		if r.ID == id && r.Version == version {
			return r, true
		}
	}
	return Report{}, false
}

// Record appends a reconciliation whose basis and conclusion are kept
// side by side in the same JSON document.
func (s *Store) Record(rec Reconciliation) {
	s.Reconciliations = append(s.Reconciliations, rec)
}
