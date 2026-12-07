package coursetrans

import "testing"

func TestAnchorTableLifecycle(t *testing.T) {
	table := NewAnchorTable()
	seg := &Segment{AnchorID: "a1", Status: StatusSynced, Translation: "x"}
	table.Put(seg)

	got, ok := table.Get("a1")
	if !ok || got.Translation != "x" {
		t.Fatalf("expected to read stored segment, got %+v ok=%v", got, ok)
	}

	if !table.MarkMismatched("a1") {
		t.Fatal("expected MarkMismatched to find the segment")
	}
	if got.Status != StatusMismatched {
		t.Fatalf("expected mismatched status, got %s", got.Status)
	}

	if table.MarkMismatched("missing") {
		t.Fatal("missing anchor should not be marked")
	}

	table.Put(&Segment{AnchorID: "a2", Status: StatusSynced})
	if ids := table.AnchorIDs(); len(ids) != 2 || ids[0] != "a1" || ids[1] != "a2" {
		t.Fatalf("unexpected anchor ids: %v", ids)
	}
}

func TestSourceHashStableAndDistinct(t *testing.T) {
	if SourceHash("hello") != SourceHash("hello") {
		t.Fatal("same text must hash identically")
	}
	if SourceHash("hello") == SourceHash("world") {
		t.Fatal("different text must hash differently")
	}
}
