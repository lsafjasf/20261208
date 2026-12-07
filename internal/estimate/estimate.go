// Package estimate derives the expected post-join row count and an
// acceptable guard interval from the two key profiles.
package estimate

import (
	"math"

	"joinaudit/internal/model"
	"joinaudit/internal/profile"
)

// Estimate is the prediction computed before the join runs.
type Estimate struct {
	Mode           string         `json:"mode"`
	LeftRows       int            `json:"left_rows"`
	RightRows      int            `json:"right_rows"`
	PointEstimate  int            `json:"point_estimate"`
	ExpectedRatio  float64        `json:"expected_ratio"`
	Interval       model.Interval `json:"interval"`
	AutoMultiplier float64        `json:"auto_multiplier_limit"`
	Tolerance      float64        `json:"statistical_tolerance"`
	PerKeyFanout   map[string]int `json:"per_key_fanout"`
	MatchedKeys    int            `json:"matched_keys"`
	UnmatchedLeft  int            `json:"unmatched_left_rows"`
	EmptyKeyLeft   int            `json:"empty_key_left_rows"`
	EmptyKeyRight  int            `json:"empty_key_right_rows"`
}

// Options controls the guard interval.
type Options struct {
	Mode          string  // "left" (default) or "inner"
	Tolerance     float64 // statistical tolerance on the point estimate
	MultiplierCap float64 // hard cap on post/left row multiplier
}

func DefaultOptions() Options {
	return Options{Mode: "left", Tolerance: 0.10, MultiplierCap: 1.5}
}

// Build computes the exact expectation implied by the multiplicities:
// output = unmatched left rows + sum(l_k * r_k). Empty-key rows are isolated
// by the join engine and reported separately, never counted as output rows.
func Build(left, right profile.KeyProfile, opts Options) Estimate {
	if opts.Mode == "" {
		opts.Mode = "left"
	}
	perKey := make(map[string]int)
	matchedKeys, matchedFanout := 0, 0
	unmatchedLeft := 0

	for k, lc := range left.Multiplicity {
		rc, ok := right.Multiplicity[k]
		if !ok {
			unmatchedLeft += lc
			continue
		}
		matchedKeys++
		fanout := lc * rc
		perKey[k] = fanout
		matchedFanout += fanout
	}

	var point int
	switch opts.Mode {
	case "inner":
		point = matchedFanout
	default:
		point = matchedFanout + unmatchedLeft
	}

	// The statistical interval covers drift around the exact point estimate.
	// The multiplier cap is a separate policy gate enforced by the guard.
	span := math.Ceil(float64(point) * opts.Tolerance)
	lower := int(math.Max(0, float64(point)-span))
	upper := point + int(span)

	ratio := 0.0
	if left.TotalRows > 0 {
		ratio = float64(point) / float64(left.TotalRows)
	}

	return Estimate{
		Mode:           opts.Mode,
		LeftRows:       left.TotalRows,
		RightRows:      right.TotalRows,
		PointEstimate:  point,
		ExpectedRatio:  round2(ratio),
		Interval:       model.Interval{Lower: lower, Upper: upper},
		AutoMultiplier: opts.MultiplierCap,
		Tolerance:      opts.Tolerance,
		PerKeyFanout:   perKey,
		MatchedKeys:    matchedKeys,
		UnmatchedLeft:  unmatchedLeft,
		EmptyKeyLeft:   left.EmptyKeyRows,
		EmptyKeyRight:  right.EmptyKeyRows,
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
