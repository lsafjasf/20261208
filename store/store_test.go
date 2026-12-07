package store

import (
	"path/filepath"
	"testing"
)

func TestWriteAndReadJSONRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "doc.json")
	want := map[string]any{"method": "block_mean", "version": "v1", "values": []float64{1, 2, 3}}
	if err := WriteJSON(path, want); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := ReadJSON(path, &got); err != nil {
		t.Fatal(err)
	}
	if got["method"] != "block_mean" || got["version"] != "v1" {
		t.Fatalf("round trip mismatch: %+v", got)
	}
}

func TestReadJSONMissingFileErrors(t *testing.T) {
	if err := ReadJSON(filepath.Join(t.TempDir(), "nope.json"), &struct{}{}); err == nil {
		t.Fatal("expected an error for a missing file")
	}
}
