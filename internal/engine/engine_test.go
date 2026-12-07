package engine

import (
	"testing"
	"time"

	"emergencyroute/internal/domain"
	"emergencyroute/internal/filter"
)

func testNow() time.Time {
	return time.Date(2026, 12, 8, 8, 0, 0, 0, time.UTC)
}

func testEdges(now time.Time, blocked bool) []domain.Edge {
	level := domain.CongestionFree
	if blocked {
		level = domain.CongestionBlocked
	}
	return []domain.Edge{
		{ID: "ab", From: "A", To: "B", BaseWeight: 4, Congestion: domain.CongestionFree, Source: filter.SourceTrafficFeed, UpdatedAt: now},
		{ID: "bd", From: "B", To: "D", BaseWeight: 2, Congestion: level, Source: filter.SourceTrafficFeed, UpdatedAt: now},
		{ID: "cd", From: "C", To: "D", BaseWeight: 8, Congestion: domain.CongestionFree, Source: filter.SourceTrafficFeed, UpdatedAt: now},
		{ID: "ac", From: "A", To: "C", BaseWeight: 1, Congestion: domain.CongestionFree, Source: filter.SourceTrafficFeed, UpdatedAt: now},
	}
}

func testResources(now time.Time) []domain.Resource {
	return []domain.Resource{
		{ID: "R1", Name: "confirmed", Location: "D", Capacity: 200, CapacityConfirmed: true, UpdatedAt: now.Add(-time.Minute), Source: filter.SourceResourceRegistry},
		{ID: "R2", Name: "unconfirmed", Location: "D", Capacity: 300, CapacityConfirmed: false, UpdatedAt: now.Add(-time.Minute), Source: filter.SourceResourceRegistry},
	}
}

func testInput(now time.Time, edges []domain.Edge) Recommendation {
	return Recommendation{
		Origin: "A", Destination: "B", Demand: 120,
		Edges:     edges,
		Resources: testResources(now),
		Criteria: filter.Criteria{
			AllowedLocations: []string{"D"},
			Demand:           120,
			MaxResourceAge:   time.Hour,
			Now:              now,
		},
		Now: now,
	}
}

func TestRecommendUnconfirmedResourceIsNeverOptimal(t *testing.T) {
	now := testNow()
	versions, err := Recommend(testInput(now, testEdges(now, false)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 2 {
		t.Fatalf("expected confirmed and unconfirmed plans, got %d", len(versions))
	}
	optimalCount := 0
	for _, version := range versions {
		if version.ResourceID == "R2" && version.Optimal {
			t.Fatal("unconfirmed-capacity plan must never be optimal")
		}
		if version.Optimal {
			optimalCount++
			if version.ResourceID != "R1" {
				t.Fatalf("only confirmed R1 may be optimal, got %s", version.ResourceID)
			}
		}
	}
	if optimalCount != 1 {
		t.Fatalf("expected exactly one optimal plan, got %d", optimalCount)
	}
}

func TestMonitorInvalidatesOnInterruptionAndRouteChange(t *testing.T) {
	now := testNow()
	existing, err := Recommend(testInput(now, testEdges(now, false)), nil)
	if err != nil {
		t.Fatal(err)
	}

	later := now.Add(20 * time.Minute)
	invalidations := Monitor(existing, testEdges(later, true), testResources(now), later)
	if len(invalidations) != 2 {
		t.Fatalf("expected both active plans invalidated, got %d", len(invalidations))
	}
	for _, version := range invalidations {
		if version.Kind != domain.KindInvalid || version.Status != domain.StatusInvalid {
			t.Fatalf("invalidations must be kind=%s status=%s", domain.KindInvalid, domain.StatusInvalid)
		}
		if version.PlanVersion == 0 {
			t.Fatal("invalidation must create a new plan version")
		}
	}
}

func TestMonitorKeepsMonitoringConfirmedPlans(t *testing.T) {
	now := testNow()
	existing, err := Recommend(testInput(now, testEdges(now, false)), nil)
	if err != nil {
		t.Fatal(err)
	}
	confirmed, err := Confirm(existing, PlanID("A", "B", "R1"), "officer", now)
	if err != nil {
		t.Fatal(err)
	}
	existing = append(existing, confirmed)

	later := now.Add(20 * time.Minute)
	invalidations := Monitor(existing, testEdges(later, true), testResources(now), later)
	found := false
	for _, version := range invalidations {
		if version.PlanID == PlanID("A", "B", "R1") {
			found = true
		}
	}
	if !found {
		t.Fatal("a manually confirmed plan must stay under monitoring and be invalidated")
	}
}

func TestConfirmRejectsInvalidPlan(t *testing.T) {
	now := testNow()
	existing, err := Recommend(testInput(now, testEdges(now, false)), nil)
	if err != nil {
		t.Fatal(err)
	}
	later := now.Add(20 * time.Minute)
	existing = append(existing, Monitor(existing, testEdges(later, true), testResources(now), later)...)

	if _, err := Confirm(existing, PlanID("A", "B", "R1"), "officer", later); err == nil {
		t.Fatal("confirming an invalidated plan must be rejected")
	}
}
