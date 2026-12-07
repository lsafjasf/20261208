package handoff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTemp(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadScopeRejectsDuplicateItems(t *testing.T) {
	path := writeTemp(t, "scope.json", `{
	  "handoff_id": "HO-1",
	  "receiver_team": "team-b",
	  "items": [
	    {"id": "X", "kind": "document", "access": {"public": true}},
	    {"id": "X", "kind": "task", "access": {"public": true}}
	  ]
	}`)
	if _, err := LoadScope(path); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("err = %v, want duplicate item error", err)
	}
}

func TestLoadScopeRejectsUnknownKind(t *testing.T) {
	path := writeTemp(t, "scope.json", `{
	  "handoff_id": "HO-1",
	  "receiver_team": "team-b",
	  "items": [{"id": "X", "kind": "slide", "access": {"public": true}}]
	}`)
	if _, err := LoadScope(path); err == nil || !strings.Contains(err.Error(), "unknown kind") {
		t.Fatalf("err = %v, want unknown kind error", err)
	}
}

func TestLoadInputsChecksHandoffIDs(t *testing.T) {
	dir := t.TempDir()
	scope := filepath.Join(dir, "scope.json")
	receipts := filepath.Join(dir, "receipts.json")
	replacements := filepath.Join(dir, "replacements.json")
	attachments := filepath.Join(dir, "attachments.json")
	if err := os.WriteFile(scope, []byte(`{
	  "handoff_id": "HO-1", "receiver_team": "team-b",
	  "items": [{"id": "DOC-1", "kind": "document", "version": "1.0",
	    "lifecycle": {"state": "active"}, "access": {"public": true}}]
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(receipts, []byte(`{"handoff_id": "HO-2", "receipts": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(replacements, []byte(`{"handoff_id": "HO-1", "documents": {}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(attachments, []byte(`{"attachments": []}`), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := LoadInputs(scope, receipts, replacements, attachments)
	if err == nil || !strings.Contains(err.Error(), "does not match scope") {
		t.Fatalf("err = %v, want handoff_id mismatch error", err)
	}
}

func TestLoadInputsSuccess(t *testing.T) {
	dir := t.TempDir()
	scope := filepath.Join(dir, "scope.json")
	receipts := filepath.Join(dir, "receipts.json")
	replacements := filepath.Join(dir, "replacements.json")
	attachments := filepath.Join(dir, "attachments.json")
	if err := os.WriteFile(scope, []byte(`{
	  "handoff_id": "HO-1", "receiver_team": "team-b",
	  "items": [{"id": "DOC-1", "kind": "document", "version": "1.0",
	    "lifecycle": {"state": "active"}, "access": {"public": true}}]
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(receipts, []byte(`{"handoff_id": "HO-1", "receipts": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(replacements, []byte(`{"handoff_id": "HO-1", "documents": {}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(attachments, []byte(`{"attachments": [{"id": "ATT-1"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	inputs, err := LoadInputs(scope, receipts, replacements, attachments)
	if err != nil {
		t.Fatal(err)
	}
	if inputs.Scope.HandoffID != "HO-1" || inputs.Replacements.Documents == nil {
		t.Fatalf("inputs = %+v", inputs)
	}
}
