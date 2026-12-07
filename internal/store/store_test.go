package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"contribution/internal/domain"
	"contribution/internal/service"
	"contribution/internal/store"
)

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "workspace.json")
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	workspace := service.NewWorkspace("ws-store", "store test", now)
	workspace.Members = append(workspace.Members, domain.Member{
		ID: "m-1", Name: "Member", Status: domain.MemberActive, JoinedAt: now,
	})
	if err := store.Save(path, workspace); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ID != workspace.ID || len(loaded.Members) != 1 {
		t.Fatalf("loaded workspace = %+v", loaded)
	}
	if loaded.SchemaVersion != domain.SchemaVersion {
		t.Fatalf("schema = %d, want %d", loaded.SchemaVersion, domain.SchemaVersion)
	}
}

func TestLoadMissingWorkspace(t *testing.T) {
	_, err := store.Load(filepath.Join(t.TempDir(), "missing.json"))
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestLoadRejectsUnsupportedSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspace.json")
	data := []byte(`{"schema_version":99}`)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(path); err == nil {
		t.Fatal("unsupported schema must fail")
	}
}
