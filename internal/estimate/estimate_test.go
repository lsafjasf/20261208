package estimate

import (
	"testing"

	"joinaudit/internal/profile"
)

func TestBuildLeftJoinExpectation(t *testing.T) {
	lp := profile.Build("l", []string{"K1", "K1", "K2", "K3", ""})
	rp := profile.Build("r", []string{"K1", "K2", "K2", "K4", ""})

	est := Build(lp, rp, DefaultOptions())

	// K1: 2*1=2, K2: 1*2=2, K3 unmatched=1, empty isolated (not counted).
	if est.PointEstimate != 5 {
		t.Fatalf("point estimate = %d, want 5", est.PointEstimate)
	}
	if est.UnmatchedLeft != 1 || est.EmptyKeyLeft != 1 || est.EmptyKeyRight != 1 {
		t.Fatalf("unmatched/empty counters wrong: %+v", est)
	}
	if est.Interval.Lower > 5 || est.Interval.Upper < 5 {
		t.Fatalf("interval %+v must contain point estimate", est.Interval)
	}
	if est.ExpectedRatio != 1.0 {
		t.Fatalf("expected ratio = %v, want 1.0", est.ExpectedRatio)
	}
}

func TestBuildInnerJoinExcludesUnmatched(t *testing.T) {
	lp := profile.Build("l", []string{"K1", "K3"})
	rp := profile.Build("r", []string{"K1", "K1"})
	opts := DefaultOptions()
	opts.Mode = "inner"

	est := Build(lp, rp, opts)
	if est.PointEstimate != 2 {
		t.Fatalf("inner join estimate = %d, want 2", est.PointEstimate)
	}
}
