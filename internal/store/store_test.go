package store

import (
	"errors"
	"path/filepath"
	"testing"

	"joinaudit/internal/model"
)

func TestPutGetRoundTripByOriginalKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "approvals.json")
	s, err := Open[model.Approval](path)
	if err != nil {
		t.Fatal(err)
	}
	want := model.Approval{JoinID: "j1", AcceptedMultiplier: 1.7, Reviewer: "r", Rationale: "why"}
	s.Put("j1", want)
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open[model.Approval](path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Get("j1")
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("round trip mismatch: %+v != %+v", got, want)
	}
	if _, err := reopened.Get("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if keys := reopened.Keys(); len(keys) != 1 || keys[0] != "j1" {
		t.Fatalf("keys = %v", keys)
	}
}
