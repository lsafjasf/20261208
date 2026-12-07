package planreview

import (
	"strings"
	"testing"
)

func TestMoveBlockInvalidatesOldDimensionReferences(t *testing.T) {
	store, _ := newMock(t)
	result, err := MoveBlock(&store.Drawing, "B-DOOR-01", 20, 10)
	if err != nil {
		t.Fatal(err)
	}
	if result.Revision != 2 {
		t.Fatalf("revision=%d, want 2", result.Revision)
	}
	if len(result.Invalidated) != 1 || result.Invalidated[0].ID != "DIM-DOOR-01" {
		t.Fatalf("door dimension must be invalidated, got %+v", result.Invalidated)
	}
	if !strings.Contains(result.Invalidated[0].Reason, "revision 1 -> 2") {
		t.Fatalf("invalidation reason should name revisions: %q", result.Invalidated[0].Reason)
	}

	for _, audit := range AuditDimensions(store.Drawing) {
		switch audit.ID {
		case "DIM-DOOR-01":
			if audit.Valid || audit.Current != 2 || audit.BlockRevision != 1 {
				t.Fatalf("stale door dimension not audited correctly: %+v", audit)
			}
		case "DIM-WINDOW-01":
			if !audit.Valid {
				t.Fatalf("unrelated window dimension must stay valid: %+v", audit)
			}
		}
	}
}

func TestStaleDimensionSurvivesJSONRoundTrip(t *testing.T) {
	store, _ := newMock(t)
	if _, err := MoveBlock(&store.Drawing, "B-DOOR-01", 5, 5); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	back, err := OpenStore(store.Dir())
	if err != nil {
		t.Fatal(err)
	}
	audits := AuditDimensions(back.Drawing)
	for _, audit := range audits {
		if audit.ID == "DIM-DOOR-01" {
			if audit.Valid || audit.Reason == "" {
				t.Fatalf("stale flag lost after round trip: %+v", audit)
			}
			return
		}
	}
	t.Fatal("door dimension missing after round trip")
}
