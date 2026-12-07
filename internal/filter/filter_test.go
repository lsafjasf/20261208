package filter

import (
	"testing"
	"time"

	"emergencyroute/internal/domain"
)

func testResource(now time.Time) domain.Resource {
	return domain.Resource{
		ID: "R", Name: "r", Location: "D",
		Capacity: 200, CapacityConfirmed: true,
		UpdatedAt: now.Add(-10 * time.Minute), Source: SourceResourceRegistry,
	}
}

func testCriteria(now time.Time) Criteria {
	return Criteria{
		AllowedLocations: []string{"D"},
		Demand:           120,
		MaxResourceAge:   30 * time.Minute,
		Now:              now,
	}
}

func TestEvaluateAllPass(t *testing.T) {
	now := time.Now()
	verdict := Evaluate(testResource(now), testCriteria(now))
	if !verdict.Eligible {
		t.Fatalf("expected eligible, got reasons %v", verdict.Reasons)
	}
}

func TestEvaluateUnconfirmedCapacityNeverEligible(t *testing.T) {
	now := time.Now()
	resource := testResource(now)
	resource.CapacityConfirmed = false
	verdict := Evaluate(resource, testCriteria(now))
	if verdict.Eligible {
		t.Fatal("unconfirmed capacity must be ineligible even when route is short")
	}
	if !verdict.CapacityUnconfirmed {
		t.Fatal("expected CapacityUnconfirmed marker")
	}
}

func TestEvaluateCapacityBelowDemand(t *testing.T) {
	now := time.Now()
	resource := testResource(now)
	resource.Capacity = 10
	criteria := testCriteria(now)
	verdict := Evaluate(resource, criteria)
	if verdict.Eligible || verdict.CapacityUnconfirmed {
		t.Fatal("small confirmed capacity is rejected but is not an unconfirmed case")
	}
}

func TestEvaluateLocationAndStaleness(t *testing.T) {
	now := time.Now()
	criteria := testCriteria(now)

	wrongLocation := testResource(now)
	wrongLocation.Location = "Z"
	if Evaluate(wrongLocation, criteria).Eligible {
		t.Fatal("resource outside allowed locations must be rejected")
	}

	stale := testResource(now)
	stale.UpdatedAt = now.Add(-2 * time.Hour)
	verdict := Evaluate(stale, criteria)
	if verdict.Eligible {
		t.Fatal("stale resource data must be rejected")
	}
	found := false
	for _, check := range verdict.Checks {
		if check.Dimension == "updatedAt" && check.Source == SourceResourceRegistry {
			found = true
		}
	}
	if !found {
		t.Fatal("updatedAt check must carry its data source")
	}
}
