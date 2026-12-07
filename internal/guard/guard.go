// Package guard compares actual post-join row counts against the estimated
// interval and decides whether downstream processing may proceed.
package guard

import (
	"time"

	"joinaudit/internal/estimate"
	"joinaudit/internal/model"
)

const (
	DecisionProceed         = "PROCEED"
	DecisionHeld            = "HELD_DOWNSTREAM_PAUSED"
	DecisionApprovedRelease = "RELEASED_WITH_APPROVAL"
)

// Decision is the auditable guard outcome.
type Decision struct {
	Outcome          string          `json:"outcome"`
	ActualRows       int             `json:"actual_rows"`
	Interval         model.Interval  `json:"interval"`
	PointEstimate    int             `json:"point_estimate"`
	ActualMultiplier float64         `json:"actual_multiplier"`
	AutoMultiplier   float64         `json:"auto_multiplier_limit"`
	WithinInterval   bool            `json:"within_interval"`
	WithinMultiplier bool            `json:"within_multiplier_cap"`
	BreachDirection  string          `json:"breach_direction,omitempty"`
	Reason           string          `json:"reason"`
	Approval         *model.Approval `json:"approval,omitempty"`
	CheckedAt        string          `json:"checked_at"`
}

// Evaluate runs the guard. An existing, unexpired approval for the same join
// and an equal-or-larger multiplier releases the run; otherwise a breach
// pauses downstream.
func Evaluate(est estimate.Estimate, actualRows, leftRows int, approval *model.Approval, now time.Time) Decision {
	mult := 0.0
	if leftRows > 0 {
		mult = float64(actualRows) / float64(leftRows)
	}

	d := Decision{
		ActualRows:       actualRows,
		Interval:         est.Interval,
		PointEstimate:    est.PointEstimate,
		ActualMultiplier: round2(mult),
		AutoMultiplier:   est.AutoMultiplier,
		WithinInterval:   actualRows >= est.Interval.Lower && actualRows <= est.Interval.Upper,
		WithinMultiplier: mult <= est.AutoMultiplier+1e-9,
		CheckedAt:        now.UTC().Format(time.RFC3339),
	}

	if d.WithinInterval && d.WithinMultiplier {
		d.Outcome = DecisionProceed
		d.Reason = "within statistical interval and multiplier cap"
		return d
	}

	if !d.WithinMultiplier {
		d.BreachDirection = "multiplier_cap_exceeded"
	} else if actualRows < est.Interval.Lower {
		d.BreachDirection = "below_lower_bound"
	} else {
		d.BreachDirection = "above_upper_bound"
	}

	if approval != nil && approvalValid(approval, now) &&
		approval.AcceptedMultiplier+1e-9 >= d.ActualMultiplier {
		d.Outcome = DecisionApprovedRelease
		d.Approval = approval
		d.Reason = "breach released by recorded manual approval (rationale + reviewer on file)"
		return d
	}

	d.Outcome = DecisionHeld
	switch d.BreachDirection {
	case "multiplier_cap_exceeded":
		d.Reason = "row multiplier exceeds auto cap: downstream paused pending manual approval"
	case "below_lower_bound":
		d.Reason = "row count below estimated lower bound: downstream paused pending manual review"
	default:
		d.Reason = "row count above estimated upper bound: downstream paused pending manual review"
	}
	return d
}

func approvalValid(a *model.Approval, now time.Time) bool {
	if a.ExpiresAt == "" {
		return true
	}
	exp, err := time.Parse(time.RFC3339, a.ExpiresAt)
	if err != nil {
		return false
	}
	return now.UTC().Before(exp)
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
