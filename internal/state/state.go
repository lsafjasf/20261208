// Package state defines the persisted store shared by all commands.
// The store is kept as JSON so every run can be audited and replayed.
package state

import (
	"encoding/json"
	"fmt"
	"os"
)

// Sample is one training/evaluation record.
type Sample struct {
	ID     string  `json:"id"`
	Source string  `json:"source"`
	Group  string  `json:"group"`
	Label  string  `json:"label"`
	Weight float64 `json:"weight"`
	Batch  string  `json:"batch"`
	Active bool    `json:"active"`
}

// MetricVersion is one recomputation of a group metric. Each version
// records the trigger batch that caused it, so old versions stay
// attributable instead of being silently overwritten.
type MetricVersion struct {
	Seq          int     `json:"seq"`
	Group        string  `json:"group"`
	Value        float64 `json:"value"`
	Denominator  float64 `json:"denominator"`
	SampleCount  int     `json:"sampleCount"`
	TriggerBatch string  `json:"triggerBatch"`
	Comparable   bool    `json:"comparable"`
}

// BatchRecord is an applied trigger batch. Distribution snapshots the
// active-group proportions right after the batch was applied, which lets
// the drift report locate the interval where comparability broke.
type BatchRecord struct {
	ID           string             `json:"id"`
	Kind         string             `json:"kind"`
	Groups       []string           `json:"affectedGroups"`
	Seq          int                `json:"seq"`
	Distribution map[string]float64 `json:"distribution"`
}

// Store is the whole persisted state.
type Store struct {
	Samples  []Sample                   `json:"samples"`
	Metrics  map[string][]MetricVersion `json:"metrics"`
	Batches  []BatchRecord              `json:"batches"`
	Baseline map[string]float64         `json:"baseline"`
}

// New returns an empty store.
func New() *Store {
	return &Store{
		Metrics:  map[string][]MetricVersion{},
		Baseline: map[string]float64{},
	}
}

// Load reads a store file; a missing file yields an empty store.
func Load(path string) (*Store, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return New(), nil
		}
		return nil, fmt.Errorf("read store: %w", err)
	}
	st := New()
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("parse store %s: %w", path, err)
	}
	if st.Metrics == nil {
		st.Metrics = map[string][]MetricVersion{}
	}
	if st.Baseline == nil {
		st.Baseline = map[string]float64{}
	}
	return st, nil
}

// Save writes the store with stable formatting.
func (s *Store) Save(path string) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encode store: %w", err)
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// ActiveSamples returns the samples still in force.
func (s *Store) ActiveSamples() []Sample {
	out := make([]Sample, 0, len(s.Samples))
	for _, sm := range s.Samples {
		if sm.Active {
			out = append(out, sm)
		}
	}
	return out
}
