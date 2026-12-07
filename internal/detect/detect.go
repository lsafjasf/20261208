package detect

import (
	"math"

	"outlierreview/internal/domain"
	"outlierreview/internal/evidence"
)

const (
	modifiedZThreshold = 3.5
	madNormalizer      = 0.6745
	iqrFenceFactor     = 1.5
)

// Result describes one record's detection outcome.
type Result struct {
	Record    domain.Record
	Reasons   []string
	Suggested *domain.Number
}

// Evaluate runs every rule against one record. Multiple reasons can fire;
// a candidate is only produced when at least one rule matches.
func Evaluate(rec domain.Record, snap domain.StatsSnapshot) Result {
	res := Result{Record: rec}
	n := rec.Original

	switch {
	case n.Raw == "":
		res.Reasons = append(res.Reasons, domain.ReasonMissing)
		return res
	case !n.Finite:
		res.Reasons = append(res.Reasons, domain.ReasonNonFinite)
		res.Suggested = clampSuggestion(n, rec.Evidence, snap)
		return res
	}

	if z, ok := modifiedZ(n.Value, snap); ok && math.Abs(z) > modifiedZThreshold {
		res.Reasons = append(res.Reasons, domain.ReasonMAD)
	}

	if beyondIQR(n.Value, snap) {
		res.Reasons = append(res.Reasons, domain.ReasonIQR)
	}

	if evidence.OutOfRange(n, rec.Evidence) {
		res.Reasons = append(res.Reasons, domain.ReasonEvidenceRange)
	}

	if len(res.Reasons) > 0 {
		res.Suggested = clampSuggestion(n, rec.Evidence, snap)
	}
	return res
}

// modifiedZ returns the robust modified z-score when MAD is usable.
func modifiedZ(v float64, snap domain.StatsSnapshot) (float64, bool) {
	if snap.N == 0 || snap.MAD == 0 {
		return 0, false
	}
	return madNormalizer * (v - snap.Median) / snap.MAD, true
}

// beyondIQR is the fallback when MAD degenerates to zero.
func beyondIQR(v float64, snap domain.StatsSnapshot) bool {
	if snap.N == 0 {
		return false
	}
	low := snap.Q1 - iqrFenceFactor*snap.IQR
	high := snap.Q3 + iqrFenceFactor*snap.IQR
	return v < low || v > high
}

// clampSuggestion derives a non-destructive suggested correction. Evidence
// bounds take precedence; otherwise the value is capped at the nearest fence.
func clampSuggestion(n domain.Number, ev domain.Evidence, snap domain.StatsSnapshot) *domain.Number {
	if !n.Finite {
		fixed := domain.ParseNumber(ev.Note)
		if fixed.Finite {
			return &fixed
		}
		fixed = domain.ParseNumber(snap.Median)
		return &fixed
	}
	target := n.Value
	if evidence.OutOfRange(n, ev) {
		if target < ev.Min {
			target = ev.Min
		} else {
			target = ev.Max
		}
	} else if snap.MAD > 0 {
		limit := modifiedZThreshold * snap.MAD / madNormalizer
		if target > snap.Median+limit {
			target = snap.Median + limit
		} else if target < snap.Median-limit {
			target = snap.Median - limit
		}
	} else if snap.N > 0 {
		low := snap.Q1 - iqrFenceFactor*snap.IQR
		high := snap.Q3 + iqrFenceFactor*snap.IQR
		if target < low {
			target = low
		} else if target > high {
			target = high
		}
	}
	fixed := domain.ParseNumber(target)
	if fixed.Equal(n) {
		return nil
	}
	return &fixed
}
