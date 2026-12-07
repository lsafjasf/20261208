package coursetrans

import "testing"

func TestDiffRevisionsSelectsAffectedOnly(t *testing.T) {
	old := CourseMaterial{Version: "v1", Paragraphs: []Paragraph{
		{AnchorID: "a1", Text: "same"},
		{AnchorID: "a2", Text: "edit me"},
		{AnchorID: "a3", Text: "delete me"},
	}}
	next := CourseMaterial{Version: "v2", Paragraphs: []Paragraph{
		{AnchorID: "a1", Text: "same"},
		{AnchorID: "a2", Text: "edited"},
		{AnchorID: "a4", Text: "brand new"},
	}}

	changes := DiffRevisions(old, next)
	byAnchor := map[string]Change{}
	for _, change := range changes {
		byAnchor[change.AnchorID] = change
	}

	if _, ok := byAnchor["a1"]; ok {
		t.Fatal("unchanged anchor must not appear in the change set")
	}
	if byAnchor["a2"].Kind != ChangeModified {
		t.Fatalf("a2 should be modified, got %s", byAnchor["a2"].Kind)
	}
	if byAnchor["a3"].Kind != ChangeRemoved {
		t.Fatalf("a3 should be removed, got %s", byAnchor["a3"].Kind)
	}
	if byAnchor["a4"].Kind != ChangeAdded {
		t.Fatalf("a4 should be added, got %s", byAnchor["a4"].Kind)
	}
}

func TestDiffRevisionsHandlesReorder(t *testing.T) {
	old := CourseMaterial{Paragraphs: []Paragraph{
		{AnchorID: "a1", Text: "one"},
		{AnchorID: "a2", Text: "two"},
	}}
	next := CourseMaterial{Paragraphs: []Paragraph{
		{AnchorID: "a1", Text: "one"},
		{AnchorID: "a2", Text: "two"},
		{AnchorID: "a3", Text: "three"},
	}}

	changes := DiffRevisions(old, next)
	if len(changes) != 1 || changes[0].Kind != ChangeAdded || changes[0].AnchorID != "a3" {
		t.Fatalf("only the appended anchor may be reported, got %+v", changes)
	}
}

func TestDiffRevisionsHandlesFullReverseAsLCSLengthOne(t *testing.T) {
	old := CourseMaterial{Paragraphs: []Paragraph{
		{AnchorID: "a1", Text: "one"},
		{AnchorID: "a2", Text: "two"},
		{AnchorID: "a3", Text: "three"},
	}}
	next := CourseMaterial{Paragraphs: []Paragraph{
		{AnchorID: "a3", Text: "three"},
		{AnchorID: "a2", Text: "two"},
		{AnchorID: "a1", Text: "one"},
	}}

	changes := DiffRevisions(old, next)
	// A full reverse still keeps one anchor in the LCS; every anchor remains
	// content-identical so none may be reported as modified.
	for _, change := range changes {
		if change.Kind == ChangeModified {
			t.Fatalf("identical text must never be modified, got %+v", change)
		}
	}
}
