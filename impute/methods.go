package impute

import (
	"time"

	"blockimpute/series"
)

// BlockMean is method version v1: every missing position inside a block gets
// the mean of all observed values. It is intentionally simple and remains
// identifiable on every estimate it ever produced.
type BlockMean struct{}

func (BlockMean) Name() string    { return "block_mean" }
func (BlockMean) Version() string { return "v1" }

func (m BlockMean) Estimate(metricID string, samples []series.Sample, block series.Block, at time.Time) ([]Estimate, error) {
	mean, err := observedMean(samples)
	if err != nil {
		return nil, err
	}
	out := make([]Estimate, 0, block.Length)
	for _, position := range block.Positions {
		out = append(out, newEstimate(metricID, m, block, position, samples[position].Timestamp, mean, at))
	}
	return out, nil
}

// LinearInterpolation is method version v2: a method upgrade that fills a
// block by interpolating between the observed neighbors bracketing it. When a
// block touches a series edge it falls back to the observed mean.
type LinearInterpolation struct{}

func (LinearInterpolation) Name() string    { return "linear_interpolation" }
func (LinearInterpolation) Version() string { return "v2" }

func (m LinearInterpolation) Estimate(metricID string, samples []series.Sample, block series.Block, at time.Time) ([]Estimate, error) {
	first, last := block.Positions[0], block.Positions[len(block.Positions)-1]
	left, hasLeft := neighborBefore(samples, first)
	right, hasRight := neighborAfter(samples, last)

	out := make([]Estimate, 0, block.Length)
	if !hasLeft || !hasRight {
		mean, err := observedMean(samples)
		if err != nil {
			return nil, err
		}
		for _, position := range block.Positions {
			out = append(out, newEstimate(metricID, m, block, position, samples[position].Timestamp, mean, at))
		}
		return out, nil
	}

	span := float64(right.Index - left.Index)
	for _, position := range block.Positions {
		weight := float64(position-left.Index) / span
		candidate := left.Value + weight*(right.Value-left.Value)
		out = append(out, newEstimate(metricID, m, block, position, samples[position].Timestamp, candidate, at))
	}
	return out, nil
}

type neighbor struct {
	Index int
	Value float64
}

func neighborBefore(samples []series.Sample, index int) (neighbor, bool) {
	for i := index - 1; i >= 0; i-- {
		if samples[i].Value != nil {
			return neighbor{Index: i, Value: *samples[i].Value}, true
		}
	}
	return neighbor{}, false
}

func neighborAfter(samples []series.Sample, index int) (neighbor, bool) {
	for i := index + 1; i < len(samples); i++ {
		if samples[i].Value != nil {
			return neighbor{Index: i, Value: *samples[i].Value}, true
		}
	}
	return neighbor{}, false
}
