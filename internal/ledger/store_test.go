package ledger

import (
	"path/filepath"
	"testing"
)

type sampleDocument struct {
	Version int    `json:"version"`
	Note    string `json:"note"`
}

func TestWriteJSONAndWriteNewFileGuard(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "version.json")
	first := sampleDocument{Version: 1, Note: "immutable"}
	if err := WriteNewFile(path, first); err != nil {
		t.Fatalf("first WriteNewFile: %v", err)
	}

	if err := WriteNewFile(path, sampleDocument{Version: 2, Note: "must fail"}); err == nil {
		t.Fatal("WriteNewFile accepted an existing immutable path")
	}

	var loaded sampleDocument
	if err := ReadJSON(path, &loaded); err != nil {
		t.Fatalf("ReadJSON: %v", err)
	}
	if loaded.Version != 1 || loaded.Note != "immutable" {
		t.Fatalf("existing document changed: %+v", loaded)
	}
}
