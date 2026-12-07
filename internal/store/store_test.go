package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"evidencechain/internal/domain"
)

func sampleFragment(now time.Time) domain.Fragment {
	return domain.Fragment{
		ID: "f1", InterviewID: "iv1",
		Span:   domain.Span{StartMS: 0, EndMS: 100},
		Anchor: domain.ChainAnchor{Topic: "topic", Person: "person", Time: now},
		Status: domain.StatusActive,
		Machine: &domain.MachineTranscript{
			Text: "machine text", Confidence: 0.8, ModelVersion: "v1", ComputedAt: now,
		},
		Pending: &domain.MachineTranscript{
			Text: "pending text", Confidence: 0.95, ModelVersion: "v2", ComputedAt: now,
		},
		Human: &domain.HumanExcerpt{
			Text: "manual", Viewpoint: "view", Reviewer: "r", ConfirmedAt: now, Locked: true,
		},
	}
}

func TestSaveAndLoadSeparatesPayloads(t *testing.T) {
	dir := t.TempDir()
	repo, err := NewJSONStore(dir)
	if err != nil {
		t.Fatalf("NewJSONStore: %v", err)
	}
	ctx := context.Background()
	now := time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC)

	if err := repo.CreateInterview(ctx, Interview{ID: "iv1", CreatedAt: now}); err != nil {
		t.Fatalf("CreateInterview: %v", err)
	}
	if err := repo.SaveFragment(ctx, sampleFragment(now)); err != nil {
		t.Fatalf("SaveFragment: %v", err)
	}
	if err := repo.AppendFragmentID(ctx, "iv1", "f1"); err != nil {
		t.Fatalf("AppendFragmentID: %v", err)
	}

	base := filepath.Join(dir, "interviews", "iv1", "fragments", "f1")
	for _, name := range []string{"fragment.json", "machine.json", "human.json"} {
		if _, err := os.Stat(filepath.Join(base, name)); err != nil {
			t.Fatalf("expected %s on disk: %v", name, err)
		}
	}

	loaded, err := repo.LoadFragment(ctx, "iv1", "f1")
	if err != nil {
		t.Fatalf("LoadFragment: %v", err)
	}
	if loaded.Machine == nil || loaded.Machine.Text != "machine text" {
		t.Fatalf("active machine record mismatch: %+v", loaded.Machine)
	}
	if loaded.Pending == nil || loaded.Pending.Text != "pending text" {
		t.Fatalf("pending record mismatch: %+v", loaded.Pending)
	}
	if loaded.Human == nil || !loaded.Human.Locked || loaded.Human.Viewpoint != "view" {
		t.Fatalf("human record mismatch: %+v", loaded.Human)
	}

	listed, err := repo.ListFragments(ctx, "iv1")
	if err != nil || len(listed) != 1 || listed[0].ID != "f1" {
		t.Fatalf("ListFragments = %v, %v", listed, err)
	}
}

func TestLoadMissingReturnsSentinel(t *testing.T) {
	repo, _ := NewJSONStore(t.TempDir())
	ctx := context.Background()
	if _, err := repo.LoadFragment(ctx, "missing", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if _, err := repo.LoadInterview(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestNoticesAreSeparateFiles(t *testing.T) {
	repo, _ := NewJSONStore(t.TempDir())
	ctx := context.Background()
	now := time.Now()
	if err := repo.CreateInterview(ctx, Interview{ID: "iv1", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveFragment(ctx, sampleFragment(now)); err != nil {
		t.Fatal(err)
	}
	n := domain.ChangeNotice{FragmentID: "f1", Kind: domain.NoticeSourceChanged, NewText: "x", CreatedAt: now}
	if err := repo.AppendNotice(ctx, "iv1", "f1", n); err != nil {
		t.Fatalf("AppendNotice: %v", err)
	}
	got, err := repo.ListNotices(ctx, "iv1", "f1")
	if err != nil || len(got) != 1 || got[0].Kind != domain.NoticeSourceChanged {
		t.Fatalf("ListNotices = %v, %v", got, err)
	}
}
