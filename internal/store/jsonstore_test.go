package store

import (
	"errors"
	"testing"

	"learninganalytics/internal/models"
)

func TestAppendOnlyAndNoDelete(t *testing.T) {
	dir := t.TempDir()
	fileStore, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = fileStore.Close() })

	first := models.AccessEvent{ActorID: "u1", Action: "query", Allowed: true}
	second := models.AccessEvent{ActorID: "u1", Action: "export", Allowed: false}
	if err := fileStore.AppendAccess(first); err != nil {
		t.Fatalf("AppendAccess first: %v", err)
	}
	if err := fileStore.AppendAccess(second); err != nil {
		t.Fatalf("AppendAccess second: %v", err)
	}

	events, err := fileStore.ListAccess()
	if err != nil {
		t.Fatalf("ListAccess: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 records, got %d", len(events))
	}
	if events[0].Seq != 1 || events[1].Seq != 2 {
		t.Fatalf("sequence must be store-assigned and monotonic, got %d and %d",
			events[0].Seq, events[1].Seq)
	}

	// History cannot be deleted.
	if err := fileStore.DeleteAccess(1); !errors.Is(err, ErrImmutable) {
		t.Fatalf("DeleteAccess must fail with ErrImmutable, got %v", err)
	}
	events, _ = fileStore.ListAccess()
	if len(events) != 2 {
		t.Fatalf("delete attempt must not remove history, got %d records", len(events))
	}
}

func TestThreeFilesAreIndependentJSONArrays(t *testing.T) {
	dir := t.TempDir()
	fileStore, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = fileStore.Close() })

	if err := fileStore.AppendAccess(models.AccessEvent{ActorID: "u"}); err != nil {
		t.Fatal(err)
	}
	if err := fileStore.AppendAuthChange(models.AuthChangeEvent{TargetID: "u", NewVersion: 1}); err != nil {
		t.Fatal(err)
	}
	if err := fileStore.AppendInterval(models.IntervalResult{Period: "p"}); err != nil {
		t.Fatal(err)
	}

	access, err := fileStore.ListAccess()
	if err != nil || len(access) != 1 {
		t.Fatalf("access trail mismatch: %v, %d", err, len(access))
	}
	auth, err := fileStore.ListAuthChanges()
	if err != nil || len(auth) != 1 || auth[0].NewVersion != 1 {
		t.Fatalf("authorization trail mismatch: %v, %+v", err, auth)
	}
	intervals, err := fileStore.ListIntervals()
	if err != nil || len(intervals) != 1 || intervals[0].Period != "p" {
		t.Fatalf("interval trail mismatch: %v, %+v", err, intervals)
	}
}

func TestSafeNameRejectsTraversal(t *testing.T) {
	for _, name := range []string{"../etc/passwd", "/abs/path", "dir/file", `a\b`, ""} {
		if _, err := safeName(name); err == nil {
			t.Fatalf("safeName accepted unsafe name %q", name)
		}
	}
	if name, err := safeName("access.json"); err != nil || name != "access.json" {
		t.Fatalf("safeName rejected a plain name: %q, %v", name, err)
	}
}
