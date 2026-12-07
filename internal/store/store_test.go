package store_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"policyreview/internal/mock"
	"policyreview/internal/review"
	"policyreview/internal/store"
)

func TestSaveLoadKeepsWorkspaceAndSeparateJSONDocuments(t *testing.T) {
	dir := t.TempDir()
	bundle := mock.NewBundle()
	review.RunScan(bundle.Workspace, time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))
	if err := store.New(dir).Save(bundle); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{store.WorkspaceFile, store.SupplementalFile, store.PermissionsFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s was not written: %v", name, err)
		}
	}
	loaded, err := store.New(dir).Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Workspace.Revision != bundle.Workspace.Revision {
		t.Fatalf("workspace revision = %d, want %d", loaded.Workspace.Revision, bundle.Workspace.Revision)
	}
	if len(loaded.Workspace.Controls) != len(bundle.Workspace.Controls) {
		t.Fatalf("controls were not round-tripped")
	}
	if len(loaded.Permissions.Controls) != len(bundle.Permissions.Controls) {
		t.Fatalf("permissions were not round-tripped")
	}
	if loaded.Supplementals.PolicyID != bundle.Workspace.PolicyID {
		t.Fatalf("default supplemental document did not inherit policy ID")
	}
}
