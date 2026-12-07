package profile

import "testing"

func TestBuildCountsDuplicatesAndEmptyKeys(t *testing.T) {
	keys := []string{"K1", "K1", "K2", "", "", "K3"}
	p := Build("src", keys)

	if p.TotalRows != 6 {
		t.Fatalf("total rows = %d, want 6", p.TotalRows)
	}
	if p.EmptyKeyRows != 2 {
		t.Fatalf("empty key rows = %d, want 2", p.EmptyKeyRows)
	}
	if p.DistinctKeys != 3 {
		t.Fatalf("distinct keys = %d, want 3", p.DistinctKeys)
	}
	if p.DuplicateRows != 2 || len(p.DuplicateKeys) != 1 || p.DuplicateKeys[0] != "K1" {
		t.Fatalf("duplicate stats wrong: %+v", p)
	}
	if p.Multiplicity["K1"] != 2 || p.Multiplicity[""] != 0 {
		t.Fatalf("multiplicity must exclude empty key, got %+v", p.Multiplicity)
	}
	if p.MaxFanout != 2 {
		t.Fatalf("max fanout = %d, want 2", p.MaxFanout)
	}
}
