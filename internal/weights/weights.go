// Package weights loads the JSON weighting rules and cross-checks
// incoming samples against known sources, labels and sampling weights.
package weights

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"driftctl/internal/state"
)

// Rule adjusts the sampling weight of one source/group pair.
type Rule struct {
	Source     string  `json:"source"`
	Group      string  `json:"group"`
	Multiplier float64 `json:"multiplier"`
}

// Weights is the JSON-kept weighting configuration.
type Weights struct {
	Default float64  `json:"default"`
	Sources []string `json:"sources"`
	Labels  []string `json:"labels"`
	Rules   []Rule   `json:"rules"`
}

// Load reads the weighting rules file.
func Load(path string) (Weights, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Weights{}, fmt.Errorf("read weights: %w", err)
	}
	var w Weights
	if err := json.Unmarshal(data, &w); err != nil {
		return Weights{}, fmt.Errorf("parse weights %s: %w", path, err)
	}
	if w.Default <= 0 {
		w.Default = 1
	}
	return w, nil
}

// Multiplier resolves the effective multiplier for a source/group pair.
func (w Weights) Multiplier(source, group string) float64 {
	best := w.Default
	matched := false
	for _, r := range w.Rules {
		if (r.Source == "" || r.Source == source) && (r.Group == "" || r.Group == group) {
			best = r.Multiplier
			matched = true
		}
	}
	_ = matched
	return best
}

// Effective returns the final sampling weight of a sample.
func (w Weights) Effective(s state.Sample) float64 {
	return s.Weight * w.Multiplier(s.Source, s.Group)
}

// Check cross-checks samples against declared sources, labels and
// positive weights. It returns human-readable issues, never fails silently.
func (w Weights) Check(samples []state.Sample) []string {
	srcOK := map[string]bool{}
	for _, s := range w.Sources {
		srcOK[s] = true
	}
	lblOK := map[string]bool{}
	for _, l := range w.Labels {
		lblOK[l] = true
	}
	var issues []string
	for _, sm := range samples {
		if len(srcOK) > 0 && !srcOK[sm.Source] {
			issues = append(issues, fmt.Sprintf("%s: unknown source %q", sm.ID, sm.Source))
		}
		if len(lblOK) > 0 && !lblOK[sm.Label] {
			issues = append(issues, fmt.Sprintf("%s: unknown label %q", sm.ID, sm.Label))
		}
		if sm.Weight <= 0 {
			issues = append(issues, fmt.Sprintf("%s: non-positive sampling weight %v", sm.ID, sm.Weight))
		}
	}
	sort.Strings(issues)
	return issues
}

// PositiveLabel reports whether a label counts as positive, using the
// first declared label as the positive class by convention.
func (w Weights) PositiveLabel() string {
	if len(w.Labels) == 0 {
		return "pos"
	}
	return w.Labels[0]
}

// String summarizes the rules for logging.
func (w Weights) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "default=%.3f sources=%v labels=%v rules=%d", w.Default, w.Sources, w.Labels, len(w.Rules))
	return b.String()
}
