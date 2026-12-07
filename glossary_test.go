package coursetrans

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func testBook() *SenseBook {
	return MockSenseBook()
}

func TestLockAndLookup(t *testing.T) {
	glossary := NewGlossary(testBook())
	anchor, err := glossary.LockTerm("bank", 0)
	if err != nil {
		t.Fatal(err)
	}
	if anchor.LockedZh != "银行" || !anchor.Locked {
		t.Fatalf("unexpected anchor: %+v", anchor)
	}
	if zh, ok := glossary.Lookup("bank"); !ok || zh != "银行" {
		t.Fatalf("locked lookup failed: %q %v", zh, ok)
	}
	if _, ok := glossary.Lookup("spring"); ok {
		t.Fatal("unlocked term must not resolve")
	}
}

func TestLockUnknownSenseErrors(t *testing.T) {
	glossary := NewGlossary(testBook())
	if _, err := glossary.LockTerm("bank", 9); err == nil {
		t.Fatal("expected error for unknown sense index")
	}
	if _, err := glossary.LockTerm("missing", 0); err == nil {
		t.Fatal("expected error for unknown term")
	}
}

func TestRollbackRestoresPreviousLockGroup(t *testing.T) {
	glossary := NewGlossary(testBook())

	if _, err := glossary.LockTerm("bank", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := glossary.LockTerm("spring scale", 0); err != nil {
		t.Fatal(err)
	}
	if depth := glossary.HistoryDepth(); depth != 2 {
		t.Fatalf("expected history depth 2, got %d", depth)
	}

	if _, err := glossary.LockTerm("spring", 1); err != nil {
		t.Fatal(err)
	}
	if _, ok := glossary.Anchor("spring"); !ok {
		t.Fatal("spring anchor should exist after lock")
	}

	ok, err := glossary.Rollback()
	if err != nil || !ok {
		t.Fatalf("rollback failed: ok=%v err=%v", ok, err)
	}
	if _, exists := glossary.Anchor("spring"); exists {
		t.Fatal("rollback must remove the spring lock added in the last group")
	}
	if zh, _ := glossary.Lookup("bank"); zh != "银行" {
		t.Fatalf("previous bank lock must survive rollback, got %q", zh)
	}

	ok, _ = glossary.Rollback()
	if !ok {
		t.Fatal("second rollback should restore the first lock group")
	}
	ok, _ = glossary.Rollback()
	if !ok {
		t.Fatal("third rollback should restore the empty initial state")
	}
	ok, _ = glossary.Rollback()
	if ok {
		t.Fatal("rollback with empty history must report failure")
	}
}

func TestSaveAnchorsJSON(t *testing.T) {
	glossary := NewGlossary(testBook())
	if _, err := glossary.LockTerm("bank", 0); err != nil {
		t.Fatal(err)
	}
	glossary.RecordOccurrence("bank", 4)

	path := filepath.Join(t.TempDir(), "anchors.json")
	if err := glossary.SaveAnchors(path, "v9"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file AnchorFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if file.Version != "v9" || len(file.Anchors) != 1 {
		t.Fatalf("unexpected anchor file: %+v", file)
	}
	if file.Anchors[0].Occurrences != 4 || file.Anchors[0].LockedZh != "银行" {
		t.Fatalf("anchor content mismatch: %+v", file.Anchors[0])
	}
}

func TestRollbackAndRecordWritesSeparateFiles(t *testing.T) {
	dir := t.TempDir()
	anchorsPath := filepath.Join(dir, "term_anchors.json")
	rollbackPath := filepath.Join(dir, "rollback_results.json")
	glossary := NewGlossary(testBook())

	if _, err := glossary.LockTerm("bank", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := glossary.LockTerm("spring", 2); err != nil {
		t.Fatal(err)
	}

	result, err := glossary.RollbackAndRecord(anchorsPath, rollbackPath, "v2")
	if err != nil {
		t.Fatal(err)
	}
	if !result.Success || len(result.LockedTerms) != 1 {
		t.Fatalf("unexpected rollback result: %+v", result)
	}

	raw, err := os.ReadFile(rollbackPath)
	if err != nil {
		t.Fatal(err)
	}
	var file RollbackFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Results) != 1 {
		t.Fatalf("expected one recorded rollback, got %d", len(file.Results))
	}

	anchorRaw, err := os.ReadFile(anchorsPath)
	if err != nil {
		t.Fatal(err)
	}
	var anchors AnchorFile
	if err := json.Unmarshal(anchorRaw, &anchors); err != nil {
		t.Fatal(err)
	}
	if len(anchors.Anchors) != 1 || anchors.Anchors[0].Term != "bank" {
		t.Fatalf("anchor file not refreshed after rollback: %+v", anchors)
	}
}
