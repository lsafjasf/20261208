package detect

import (
	"math"
	"sort"

	"outlierreview/internal/domain"
)

const smallSampleN = 8

// Snapshot computes the historical distribution for one field using only
// finite observations. Non-finite and missing values are excluded because they
// cannot participate in median/MAD math.
func Snapshot(field string, records []domain.Record) domain.StatsSnapshot {
	values := make([]float64, 0, len(records))
	sum := 0.0
	for _, rec := range records {
		if rec.Field != field || !rec.Original.Finite {
			continue
		}
		values = append(values, rec.Original.Value)
		sum += rec.Original.Value
	}
	snap := domain.StatsSnapshot{Field: field, N: len(values), SmallN: len(values) < smallSampleN}
	if len(values) == 0 {
		return snap
	}
	sort.Float64s(values)
	snap.Median = quantileSorted(values, 0.5)
	snap.Q1 = quantileSorted(values, 0.25)
	snap.Q3 = quantileSorted(values, 0.75)
	snap.IQR = snap.Q3 - snap.Q1
	snap.Mean = sum / float64(len(values))

	devs := make([]float64, len(values))
	for i, v := range values {
		devs[i] = math.Abs(v - snap.Median)
	}
	sort.Float64s(devs)
	snap.MAD = quantileSorted(devs, 0.5)
	return snap
}

// quantileSorted implements the linear-interpolation quantile used by R-7.
func quantileSorted(sorted []float64, p float64) float64 {
	if len(sorted) == 1 {
		return sorted[0]
	}
	pos := p * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return sorted[lo]
	}
	frac := pos - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}

// Fields returns the distinct field names in deterministic order.
func Fields(records []domain.Record) []string {
	seen := map[string]bool{}
	fields := make([]string, 0)
	for _, rec := range records {
		if !seen[rec.Field] {
			seen[rec.Field] = true
			fields = append(fields, rec.Field)
		}
	}
	sort.Strings(fields)
	return fields
}
