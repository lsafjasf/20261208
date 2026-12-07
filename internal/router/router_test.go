package router

import (
	"testing"
	"time"

	"emergencyroute/internal/domain"
)

func sampleEdges(now time.Time, blocked bool) []domain.Edge {
	level := domain.CongestionFree
	if blocked {
		level = domain.CongestionBlocked
	}
	return []domain.Edge{
		{ID: "ab", From: "A", To: "B", BaseWeight: 4, Congestion: domain.CongestionFree, UpdatedAt: now},
		{ID: "ac", From: "A", To: "C", BaseWeight: 3, Congestion: domain.CongestionLight, UpdatedAt: now},
		{ID: "bd", From: "B", To: "D", BaseWeight: 2, Congestion: level, UpdatedAt: now},
		{ID: "cd", From: "C", To: "D", BaseWeight: 4, Congestion: domain.CongestionHeavy, UpdatedAt: now},
	}
}

func TestFindPicksShortestOpenRoute(t *testing.T) {
	now := time.Now()
	route := NewGraph(sampleEdges(now, false)).Find("A", "D")
	if route == nil {
		t.Fatal("expected a route")
	}
	want := []string{"ab", "bd"}
	if len(route.EdgeIDs) != len(want) {
		t.Fatalf("got %v, want %v", route.EdgeIDs, want)
	}
	for i := range want {
		if route.EdgeIDs[i] != want[i] {
			t.Fatalf("got %v, want %v", route.EdgeIDs, want)
		}
	}
}

func TestFindBlockedEdgeReroutes(t *testing.T) {
	now := time.Now()
	route := NewGraph(sampleEdges(now, true)).Find("A", "D")
	if route == nil {
		t.Fatal("detour via C should still be reachable")
	}
	want := []string{"ac", "cd"}
	if len(route.EdgeIDs) != len(want) || route.EdgeIDs[0] != want[0] || route.EdgeIDs[1] != want[1] {
		t.Fatalf("got %v, want %v", route.EdgeIDs, want)
	}
}

func TestFindUnreachableReturnsNil(t *testing.T) {
	now := time.Now()
	edges := sampleEdges(now, true)
	edges = edges[:2]
	if route := NewGraph(edges).Find("A", "D"); route != nil {
		t.Fatalf("D should be unreachable, got %v", route.EdgeIDs)
	}
}

func TestFindIsDeterministic(t *testing.T) {
	now := time.Now()
	first := NewGraph(sampleEdges(now, false)).Find("A", "D")
	for range 10 {
		again := NewGraph(sampleEdges(now, false)).Find("A", "D")
		if !SameRoute(first, again) {
			t.Fatal("repeated runs on the same snapshot must return the same route")
		}
	}
}
