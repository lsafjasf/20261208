// Package engine applies trigger batches one at a time and recomputes
// only the affected groups, always rebuilding denominators from the
// currently active samples instead of reusing old ones.
package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"

	"driftctl/internal/drift"
	"driftctl/internal/state"
	"driftctl/internal/weights"
)

// Batch kinds. A batch is exactly one kind: label revisions and sample
// deletions must never take effect silently in the same batch.
const (
	KindIngest        = "ingest"
	KindWithdraw      = "withdraw"
	KindLabelRevision = "label_revision"
	KindDeletion      = "deletion"
)

// Relabel changes the label of one sample.
type Relabel struct {
	ID       string `json:"id"`
	NewLabel string `json:"newLabel"`
}

// Batch is a trigger batch loaded from JSON.
type Batch struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	TargetBatch string         `json:"targetBatch,omitempty"`
	SampleIDs   []string       `json:"sampleIds,omitempty"`
	Relabels    []Relabel      `json:"relabels,omitempty"`
	Samples     []state.Sample `json:"samples,omitempty"`
}

// LoadBatch reads a trigger batch file.
func LoadBatch(path string) (Batch, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Batch{}, fmt.Errorf("read batch: %w", err)
	}
	var b Batch
	if err := json.Unmarshal(data, &b); err != nil {
		return Batch{}, fmt.Errorf("parse batch %s: %w", path, err)
	}
	return b, nil
}

// Validate enforces the one-kind-per-batch rule before anything applies.
func Validate(b Batch) error {
	if b.ID == "" {
		return fmt.Errorf("batch id is required")
	}
	switch b.Kind {
	case KindIngest, KindWithdraw, KindLabelRevision, KindDeletion:
	default:
		return fmt.Errorf("batch %s: unknown kind %q", b.ID, b.Kind)
	}
	if len(b.Relabels) > 0 && b.Kind != KindLabelRevision {
		return fmt.Errorf("batch %s: relabels require kind %q", b.ID, KindLabelRevision)
	}
	if len(b.SampleIDs) > 0 && b.Kind == KindLabelRevision {
		return fmt.Errorf("batch %s: label revision and deletion cannot take effect in the same batch; split them and apply sequentially", b.ID)
	}
	return nil
}

// Apply validates and applies one batch, then recomputes the affected
// groups and records the batch with its distribution snapshot.
func Apply(st *state.Store, w weights.Weights, b Batch) ([]string, error) {
	if err := Validate(b); err != nil {
		return nil, err
	}
	for _, prev := range st.Batches {
		if prev.ID == b.ID {
			return nil, fmt.Errorf("batch %s already applied (seq %d)", b.ID, prev.Seq)
		}
	}
	var groups []string
	var err error
	switch b.Kind {
	case KindIngest:
		groups, err = applyIngest(st, w, b)
	case KindWithdraw:
		groups, err = applyWithdraw(st, b)
	case KindLabelRevision:
		groups, err = applyRelabels(st, w, b)
	case KindDeletion:
		groups, err = applyDeletion(st, b)
	}
	if err != nil {
		return nil, err
	}
	if len(st.Baseline) == 0 {
		st.Baseline = drift.Proportions(st.ActiveSamples())
	}
	RecomputeGroups(st, w, groups, b.ID)
	seq := len(st.Batches) + 1
	st.Batches = append(st.Batches, state.BatchRecord{
		ID:           b.ID,
		Kind:         b.Kind,
		Groups:       groups,
		Seq:          seq,
		Distribution: drift.Proportions(st.ActiveSamples()),
	})
	iv := drift.Locate(st.Baseline, st.Batches, drift.Proportions(st.ActiveSamples()))
	drift.MarkComparability(st, iv)
	return groups, nil
}

// RecomputeGroups rebuilds each group's metric from active samples only.
// The denominator is the sum of effective weights of the samples that
// remain active right now; a stale denominator is never carried over.
func RecomputeGroups(st *state.Store, w weights.Weights, groups []string, trigger string) {
	pos := w.PositiveLabel()
	byGroup := map[string][]state.Sample{}
	for _, s := range st.ActiveSamples() {
		byGroup[s.Group] = append(byGroup[s.Group], s)
	}
	for _, g := range groups {
		samples := byGroup[g]
		denom := 0.0
		numer := 0.0
		for _, s := range samples {
			ew := w.Effective(s)
			denom += ew
			if s.Label == pos {
				numer += ew
			}
		}
		value := 0.0
		if denom > 0 {
			value = numer / denom
		}
		versions := st.Metrics[g]
		st.Metrics[g] = append(versions, state.MetricVersion{
			Seq:          len(versions) + 1,
			Group:        g,
			Value:        value,
			Denominator:  denom,
			SampleCount:  len(samples),
			TriggerBatch: trigger,
			Comparable:   true,
		})
	}
}

func applyIngest(st *state.Store, w weights.Weights, b Batch) ([]string, error) {
	if len(b.Samples) == 0 {
		return nil, fmt.Errorf("batch %s: ingest requires samples", b.ID)
	}
	seen := map[string]bool{}
	for _, s := range st.Samples {
		seen[s.ID] = true
	}
	groups := map[string]bool{}
	for _, s := range b.Samples {
		if seen[s.ID] {
			return nil, fmt.Errorf("batch %s: duplicate sample id %q", b.ID, s.ID)
		}
		seen[s.ID] = true
		s.Batch = b.ID
		s.Active = true
		st.Samples = append(st.Samples, s)
		groups[s.Group] = true
	}
	return sortedKeys(groups), nil
}

func applyWithdraw(st *state.Store, b Batch) ([]string, error) {
	if b.TargetBatch == "" {
		return nil, fmt.Errorf("batch %s: withdraw requires targetBatch", b.ID)
	}
	groups := map[string]bool{}
	found := 0
	for i := range st.Samples {
		if st.Samples[i].Batch == b.TargetBatch && st.Samples[i].Active {
			st.Samples[i].Active = false
			groups[st.Samples[i].Group] = true
			found++
		}
	}
	if found == 0 {
		return nil, fmt.Errorf("batch %s: no active samples from target batch %q", b.ID, b.TargetBatch)
	}
	return sortedKeys(groups), nil
}

func applyRelabels(st *state.Store, w weights.Weights, b Batch) ([]string, error) {
	if len(b.Relabels) == 0 {
		return nil, fmt.Errorf("batch %s: label_revision requires relabels", b.ID)
	}
	lblOK := map[string]bool{}
	for _, l := range w.Labels {
		lblOK[l] = true
	}
	index := map[string]int{}
	for i, s := range st.Samples {
		index[s.ID] = i
	}
	groups := map[string]bool{}
	for _, r := range b.Relabels {
		i, ok := index[r.ID]
		if !ok {
			return nil, fmt.Errorf("batch %s: unknown sample %q", b.ID, r.ID)
		}
		if len(lblOK) > 0 && !lblOK[r.NewLabel] {
			return nil, fmt.Errorf("batch %s: unknown label %q for sample %q", b.ID, r.NewLabel, r.ID)
		}
		if !st.Samples[i].Active {
			return nil, fmt.Errorf("batch %s: sample %q is not active", b.ID, r.ID)
		}
		st.Samples[i].Label = r.NewLabel
		groups[st.Samples[i].Group] = true
	}
	return sortedKeys(groups), nil
}

func applyDeletion(st *state.Store, b Batch) ([]string, error) {
	if len(b.SampleIDs) == 0 {
		return nil, fmt.Errorf("batch %s: deletion requires sampleIds", b.ID)
	}
	index := map[string]int{}
	for i, s := range st.Samples {
		index[s.ID] = i
	}
	groups := map[string]bool{}
	for _, id := range b.SampleIDs {
		i, ok := index[id]
		if !ok {
			return nil, fmt.Errorf("batch %s: unknown sample %q", b.ID, id)
		}
		if !st.Samples[i].Active {
			return nil, fmt.Errorf("batch %s: sample %q already inactive", b.ID, id)
		}
		st.Samples[i].Active = false
		groups[st.Samples[i].Group] = true
	}
	return sortedKeys(groups), nil
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
