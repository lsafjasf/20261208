package planreview

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Store keeps the annotation document and each audit artifact in a
// separate JSON file. Scale bases and human review edits never overwrite
// the model recognition file.
type Store struct {
	dir         string
	Drawing     Drawing       `json:"drawing"`
	Issues      []Issue       `json:"issues"`
	Recognition []Recognition `json:"recognition"`
	ScaleBases  []ScaleBasis  `json:"scale_bases"`
	Reviews     []ReviewEdit  `json:"reviews"`
}

func OpenStore(dir string) (*Store, error) {
	s := &Store{dir: dir}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Dir() string {
	return s.dir
}

// ImagePath resolves drawing.ImagePath relative to the store directory,
// which is how the local mock and CLI refer to the original raster.
func (s *Store) ImagePath() string {
	if filepath.IsAbs(s.Drawing.ImagePath) {
		return s.Drawing.ImagePath
	}
	return filepath.Join(s.dir, s.Drawing.ImagePath)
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
	if err := read("drawing.json", &s.Drawing); err != nil {
		return err
	}
	if err := read("issues.json", &s.Issues); err != nil {
		return err
	}
	if err := read("recognition.json", &s.Recognition); err != nil {
		return err
	}
	if err := read("scale_basis.json", &s.ScaleBases); err != nil {
		return err
	}
	return read("reviews.json", &s.Reviews)
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// Save writes each concern to its own JSON file.
func (s *Store) Save() error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	files := []struct {
		name  string
		value any
	}{
		{"drawing.json", &s.Drawing},
		{"issues.json", &s.Issues},
		{"recognition.json", &s.Recognition},
		{"scale_basis.json", &s.ScaleBases},
		{"reviews.json", &s.Reviews},
	}
	for _, file := range files {
		if err := writeJSON(filepath.Join(s.dir, file.name), file.value); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) IssueByID(id string) (Issue, bool) {
	for _, issue := range s.Issues {
		if issue.ID == id {
			return issue, true
		}
	}
	return Issue{}, false
}

func (s *Store) AddScaleBasis(basis ScaleBasis) {
	s.ScaleBases = append(s.ScaleBases, basis)
}
