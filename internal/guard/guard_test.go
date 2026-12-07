package guard

import (
	"testing"
	"time"

	"joinaudit/internal/estimate"
	"joinaudit/internal/model"
	"joinaudit/internal/profile"
)

func fixture(t *testing.T, cap float64) estimate.Estimate {
	t.Helper()
	lp := profile.Build("l", []string{"K1", "K2", "K3", "K4", "K5"})
	rp := profile.Build("r", []string{"K1", "K2", "K3"})
	opts := estimate.DefaultOptions()
	opts.MultiplierCap = cap
	return estimate.Build(lp, rp, opts)
}

func TestProceedWithinIntervalAndCap(t *testing.T) {
	est := fixture(t, 1.5)
	dec := Evaluate(est, 5, 5, nil, time.Now())
	if dec.Outcome != DecisionProceed || !dec.WithinMultiplier {
		t.Fatalf("expected proceed, got %+v", dec)
	}
}

func TestMultiplierCapBreachPausesWithoutApproval(t *testing.T) {
	est := fixture(t, 1.0)
	dec := Evaluate(est, 6, 5, nil, time.Now())
	if dec.Outcome != DecisionHeld || dec.BreachDirection != "multiplier_cap_exceeded" {
		t.Fatalf("expected held cap breach, got %+v", dec)
	}
}

func TestApprovalReleasesBreach(t *testing.T) {
	est := fixture(t, 1.0)
	approval := &model.Approval{
		JoinID: "j", AcceptedMultiplier: 1.2,
		Rationale: "accepted fanout", Reviewer: "m.chen",
	}
	dec := Evaluate(est, 6, 5, approval, time.Now())
	if dec.Outcome != DecisionApprovedRelease || dec.Approval == nil {
		t.Fatalf("expected approved release, got %+v", dec)
	}
}

func TestInsufficientApprovalStillHolds(t *testing.T) {
	est := fixture(t, 1.0)
	approval := &model.Approval{JoinID: "j", AcceptedMultiplier: 0.9}
	dec := Evaluate(est, 6, 5, approval, time.Now())
	if dec.Outcome != DecisionHeld {
		t.Fatalf("approval below actual multiplier must not release, got %+v", dec)
	}
}

func TestExpiredApprovalStillHolds(t *testing.T) {
	est := fixture(t, 1.0)
	approval := &model.Approval{
		JoinID: "j", AcceptedMultiplier: 2.0,
		ExpiresAt: "2000-01-01T00:00:00Z",
	}
	dec := Evaluate(est, 6, 5, approval, time.Now())
	if dec.Outcome != DecisionHeld {
		t.Fatalf("expired approval must not release, got %+v", dec)
	}
}

func TestLowerBoundBreach(t *testing.T) {
	est := fixture(t, 1.5)
	dec := Evaluate(est, 3, 5, nil, time.Now())
	if dec.Outcome != DecisionHeld || dec.BreachDirection != "below_lower_bound" {
		t.Fatalf("expected lower-bound breach, got %+v", dec)
	}
}
