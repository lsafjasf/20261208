// Package drift measures population shift between the baseline group
// distribution and later snapshots, and marks the interval in which
// older metrics stop being comparable.
package drift

import (
	"math"
	"sort"

	"driftctl/internal/state"
)

// PSI thresholds: below 0.1 the population is stable, below 0.25 the
// shift is moderate, at or above 0.25 it is significant.
const (
	ModerateThreshold    = 0.1
	SignificantThreshold = 0.25
	eps                  = 1e-6
)

// Proportions computes the active-sample share of each group.
func Proportions(samples []state.Sample) map[string]float64 {
	counts := map[string]float64{}
	total := 0.0
	for _, s := range samples {
		counts[s.Group]++
		total++
	}
	out := map[string]float64{}
	if total == 0 {
		return out
	}
	for g, c := range counts {
		out[g] = c / total
	}
	return out
}

// PSI computes the population stability index per group and in total.
func PSI(base, curr map[string]float64) (total float64, perGroup map[string]float64) {
	perGroup = map[string]float64{}
	groups := map[string]bool{}
	for g := range base {
		groups[g] = true
	}
	for g := range curr {
		groups[g] = true
	}
	for g := range groups {
		p := math.Max(base[g], eps)
		q := math.Max(curr[g], eps)
		v := (p - q) * math.Log(p/q)
		perGroup[g] = v
		total += v
	}
	return total, perGroup
}

// Severity classifies a PSI value.
func Severity(psi float64) string {
	switch {
	case psi >= SignificantThreshold:
		return "significant"
	case psi >= ModerateThreshold:
		return "moderate"
	default:
		return "stable"
	}
}

// Interval describes the batch span where drift became significant.
type Interval struct {
	OnsetBatch string  `json:"onsetBatch"`
	OnsetSeq   int     `json:"onsetSeq"`
	CurrentPSI float64 `json:"currentPSI"`
	Severity   string  `json:"severity"`
}

// Locate finds the first applied batch whose snapshot already drifts
// significantly from baseline. Metrics triggered before that batch are
// no longer comparable to current ones.
func Locate(baseline map[string]float64, batches []state.BatchRecord, curr map[string]float64) *Interval {
	cur, _ := PSI(baseline, curr)
	iv := &Interval{CurrentPSI: cur, Severity: Severity(cur)}
	ordered := append([]state.BatchRecord(nil), batches...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Seq < ordered[j].Seq })
	for _, b := range ordered {
		psi, _ := PSI(baseline, b.Distribution)
		if psi >= SignificantThreshold {
			iv.OnsetBatch = b.ID
			iv.OnsetSeq = b.Seq
			return iv
		}
	}
	return iv
}

// MarkComparability flags metric versions: anything triggered before the
// drift onset batch is incomparable with the current population.
func MarkComparability(st *state.Store, iv *Interval) {
	triggerSeq := map[string]int{}
	for _, b := range st.Batches {
		triggerSeq[b.ID] = b.Seq
	}
	for group, versions := range st.Metrics {
		for i := range versions {
			v := &versions[i]
			v.Comparable = true
			if iv != nil && iv.OnsetSeq > 0 && iv.Severity == "significant" {
				if seq, ok := triggerSeq[v.TriggerBatch]; ok && seq < iv.OnsetSeq {
					v.Comparable = false
				}
			}
		}
		st.Metrics[group] = versions
	}
}
