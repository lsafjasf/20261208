package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"faultrca/internal/domain"
)

func TestLoadSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	state, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	state.Logs = []domain.LogRecord{
		{ID: "L1", OccurredAt: time.Now().UTC(), DeviceID: "D1", BatchID: "B1", Shift: "S1", FaultCode: "F1", Severity: domain.SeverityWarning},
	}
	state.Repairs = []domain.RepairRecord{{ID: "R1", DeviceID: "D1", Action: "fixed"}}
	if err := st.Save(state); err != nil {
		t.Fatal(err)
	}

	reloaded, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Logs) != 1 || reloaded.Logs[0].ID != "L1" {
		t.Fatalf("logs did not round-trip: %+v", reloaded.Logs)
	}
	if len(reloaded.Repairs) != 1 || reloaded.Repairs[0].Action != "fixed" {
		t.Fatalf("repairs did not round-trip: %+v", reloaded.Repairs)
	}

	// Every required JSON section exists on disk.
	for _, name := range []string{FileLogs, FileExclusions, FileVersions, FileBackfills, FileRepairs, FileReplay} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("expected persisted file %s: %v", name, err)
		}
	}
	// Temp files are committed away.
	if _, err := os.Stat(filepath.Join(dir, FileLogs+".tmp")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp file should be removed, got %v", err)
	}
}

func TestRepairRecordsAreImmutable(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	original := domain.RepairRecord{ID: "R1", DeviceID: "D1", Action: "original"}
	if err := st.AppendRepair(original); err != nil {
		t.Fatal(err)
	}

	state, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	// Any attempt to alter a completed repair must be rejected by Save.
	state.Repairs[0].Action = "tampered"
	err = st.Save(state)
	if !errors.Is(err, ErrImmutable) {
		t.Fatalf("expected ErrImmutable, got %v", err)
	}

	// Duplicate append is also rejected.
	if err := st.AppendRepair(original); !errors.Is(err, ErrImmutable) {
		t.Fatalf("duplicate repair should be rejected, got %v", err)
	}

	reloaded, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Repairs[0].Action != "original" {
		t.Fatalf("repair was modified: %+v", reloaded.Repairs[0])
	}
}

func TestRootConfinesAccess(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	// A traversal attempt must be blocked by the confined root.
	if _, err := st.root.Open("../../etc/passwd"); err == nil {
		t.Fatal("expected traversal outside state root to be rejected")
	}
}
