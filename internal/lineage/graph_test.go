package lineage

import (
	"reflect"
	"testing"
)

func testGraph() *Graph {
	return Build(Registry{
		Metrics: []Metric{{ID: "old"}, {ID: "alias"}, {ID: "d1"}, {ID: "d2"}},
		Edges: []Edge{
			{From: "alias", To: "old", Kind: EdgeAlias},
			{From: "d1", To: "old", Kind: EdgeDerived},
			{From: "d2", To: "d1", Kind: EdgeDerived},
		},
	})
}

func TestDependentsFollowsAliasAndDerived(t *testing.T) {
	got := testGraph().Dependents("old")
	want := []string{"alias", "d1", "d2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Dependents = %v, want %v", got, want)
	}
}

func TestDependentsCycleSafe(t *testing.T) {
	g := Build(Registry{
		Edges: []Edge{
			{From: "a", To: "old", Kind: EdgeAlias},
			{From: "old", To: "a", Kind: EdgeDerived},
		},
	})
	got := g.Dependents("old")
	if !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("cycle traversal got %v", got)
	}
}

func TestDependencyPathAndEdgeKinds(t *testing.T) {
	g := testGraph()

	aliasPath := g.DependencyPath("alias", "old")
	if !reflect.DeepEqual(aliasPath, []string{"alias", "old"}) {
		t.Fatalf("alias path = %v", aliasPath)
	}
	if kinds := g.EdgeKindsOnPath(aliasPath); !reflect.DeepEqual(kinds, []EdgeKind{EdgeAlias}) {
		t.Fatalf("alias edge kinds = %v", kinds)
	}

	derivedPath := g.DependencyPath("d2", "old")
	if !reflect.DeepEqual(derivedPath, []string{"d2", "d1", "old"}) {
		t.Fatalf("derived path = %v", derivedPath)
	}
	wantKinds := []EdgeKind{EdgeDerived, EdgeDerived}
	if kinds := g.EdgeKindsOnPath(derivedPath); !reflect.DeepEqual(kinds, wantKinds) {
		t.Fatalf("derived edge kinds = %v, want %v", kinds, wantKinds)
	}

	if path := g.DependencyPath("old", "missing"); path != nil {
		t.Fatalf("expected nil path, got %v", path)
	}
}
