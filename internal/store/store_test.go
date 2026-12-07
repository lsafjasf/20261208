package store

import (
	"path/filepath"
	"testing"
	"time"

	"emergencyroute/internal/domain"
)

func TestAppendNeverOverwritesOldVersions(t *testing.T) {
	storage := New(filepath.Join(t.TempDir(), "plans.json"))
	now := time.Now()

	first := domain.PlanVersion{
		PlanID: "p", PlanVersion: 1, Kind: domain.KindRecommend,
		Status: domain.StatusActive, Source: "test", CreatedAt: now,
	}
	if err := storage.Append(first); err != nil {
		t.Fatal(err)
	}
	second := domain.PlanVersion{
		PlanID: "p", PlanVersion: 2, Kind: domain.KindInvalid,
		Status: domain.StatusInvalid, Source: "test", CreatedAt: now,
	}
	if err := storage.Append(second); err != nil {
		t.Fatal(err)
	}

	versions, err := storage.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 2 || versions[0].Seq != 1 || versions[1].Seq != 2 {
		t.Fatalf("append-only store must preserve both versions, got %+v", versions)
	}
	if versions[0].PlanVersion != 1 || versions[0].Status != domain.StatusActive {
		t.Fatal("original version must remain immutable after a newer version is appended")
	}

	state := Replay(versions)["p"]
	if state.Status != domain.StatusInvalid || state.PlanVersion != 2 {
		t.Fatalf("replay must reflect the latest version, got %+v", state)
	}
}

func TestNextPlanVersion(t *testing.T) {
	versions := []domain.PlanVersion{
		{PlanID: "p", PlanVersion: 1},
		{PlanID: "p", PlanVersion: 2},
		{PlanID: "q", PlanVersion: 1},
	}
	if got := NextPlanVersion(versions, "p"); got != 3 {
		t.Fatalf("p next version = %d, want 3", got)
	}
	if got := NextPlanVersion(versions, "new"); got != 1 {
		t.Fatalf("new plan next version = %d, want 1", got)
	}
}
