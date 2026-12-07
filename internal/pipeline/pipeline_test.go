package pipeline

import (
	"context"
	"errors"
	"testing"
	"time"

	"evidencechain/internal/clock"
	"evidencechain/internal/domain"
	"evidencechain/internal/store"
	"evidencechain/internal/transcribe"
)

const (
	v1 = "test-v1"
	v2 = "test-v2"
)

func newTestPipeline(t *testing.T) (*Pipeline, *clock.Fixed, []transcribe.AudioSegment) {
	t.Helper()
	repo, err := store.NewJSONStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 8, 2, 0, 0, 0, time.UTC)
	clk := &clock.Fixed{T: base}
	segs := []transcribe.AudioSegment{
		{
			ID: "f1", Span: domain.Span{StartMS: 0, EndMS: 100},
			Anchor: domain.ChainAnchor{Topic: "T", Person: "P", Time: base},
			Takes: map[string][]string{
				v1: {"我", "我", "认为", "没问题"},
				v2: {"我", "认为", "基本", "没问题"},
			},
		},
		{
			ID: "f2", Span: domain.Span{StartMS: 100, EndMS: 200},
			Anchor: domain.ChainAnchor{Topic: "T", Person: "Q", Time: base},
			Takes: map[string][]string{
				v1: {"供应商", transcribe.UnclearToken, "延迟"},
				v2: {"供应商", transcribe.UnclearToken, "延迟", "了"},
			},
		},
	}
	pl := &Pipeline{
		Repo: repo, Clock: clk, ConfidenceThreshold: 0.85,
		ASR: &transcribe.Engine{Version: v1, Now: clk.Now},
	}
	return pl, clk, segs
}

func ingest(t *testing.T, pl *Pipeline, segs []transcribe.AudioSegment) {
	t.Helper()
	ctx := context.Background()
	if err := pl.Repo.(*store.JSONStore).CreateInterview(ctx, store.Interview{ID: "iv", CreatedAt: pl.Clock.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := pl.Ingest(ctx, "iv", segs); err != nil {
		t.Fatalf("Ingest: %v", err)
	}
}

func TestIngestBaselineBecomesActive(t *testing.T) {
	pl, _, segs := newTestPipeline(t)
	ingest(t, pl, segs)
	f, err := pl.Repo.LoadFragment(context.Background(), "iv", "f1")
	if err != nil {
		t.Fatal(err)
	}
	if f.Status != domain.StatusActive || f.Machine == nil || f.Pending != nil {
		t.Fatalf("baseline fragment state wrong: %+v", f)
	}
	if f.Machine.Text != "我认为没问题" {
		t.Fatalf("repetition not cleaned: %q", f.Machine.Text)
	}
}

func TestRetranscribeStagesPendingAndKeepsOldEvidence(t *testing.T) {
	pl, clk, segs := newTestPipeline(t)
	ingest(t, pl, segs)
	ctx := context.Background()

	clk.Add(time.Hour)
	pl.ASR = &transcribe.Engine{Version: v2, Now: clk.Now}
	rep, err := pl.Retranscribe(ctx, "iv", segs)
	if err != nil {
		t.Fatalf("Retranscribe: %v", err)
	}
	if len(rep.Affected) != 2 {
		t.Fatalf("affected = %v, want both fragments", rep.Affected)
	}

	f1, _ := pl.Repo.LoadFragment(ctx, "iv", "f1")
	if f1.Machine.Text != "我认为没问题" {
		t.Fatalf("old evidence was overwritten: %q", f1.Machine.Text)
	}
	if f1.Pending == nil || f1.Pending.Text != "我认为基本没问题" {
		t.Fatalf("new result not staged as pending: %+v", f1.Pending)
	}

	// Approval promotes pending; rejection must leave old evidence intact.
	if _, err := pl.Approve(ctx, "iv", "f1"); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	f1, _ = pl.Repo.LoadFragment(ctx, "iv", "f1")
	if f1.Machine.Text != "我认为基本没问题" || f1.Pending != nil {
		t.Fatalf("approval did not promote pending: %+v", f1)
	}

	f2Before, _ := pl.Repo.LoadFragment(ctx, "iv", "f2")
	oldF2 := f2Before.Machine.Text
	if _, err := pl.Reject(ctx, "iv", "f2"); err != nil {
		t.Fatalf("Reject: %v", err)
	}
	f2, _ := pl.Repo.LoadFragment(ctx, "iv", "f2")
	if f2.Machine.Text != oldF2 || f2.Pending != nil {
		t.Fatalf("reject altered evidence: %+v", f2)
	}
}

func TestUnchangedFragmentsAreNotRewritten(t *testing.T) {
	pl, clk, segs := newTestPipeline(t)
	ingest(t, pl, segs)
	ctx := context.Background()

	// Re-run the same model: text is identical, so fragments must be untouched.
	sameEngine := &transcribe.Engine{Version: v1, Now: clk.Now}
	pl.ASR = sameEngine
	rep, err := pl.Retranscribe(ctx, "iv", segs)
	if err != nil {
		t.Fatalf("Retranscribe: %v", err)
	}
	if len(rep.Unchanged) != 2 || len(rep.Affected) != 0 {
		t.Fatalf("expected all unchanged, got %+v", rep)
	}
}

func TestLowConfidenceLocksExcerptAndNoticesSourceChange(t *testing.T) {
	pl, clk, segs := newTestPipeline(t)
	ingest(t, pl, segs)
	ctx := context.Background()

	// f2 baseline confidence is below threshold (one unclear token: 0.99-0.15=0.84).
	confirmed, err := pl.ConfirmExcerpt(ctx, "iv", "f2", "reviewer", "供应商延迟", "供应链观点")
	if err != nil {
		t.Fatalf("ConfirmExcerpt: %v", err)
	}
	if confirmed.Human == nil || !confirmed.Human.Locked {
		t.Fatalf("excerpt should be locked at low confidence: %+v", confirmed.Human)
	}

	clk.Add(time.Hour)
	pl.ASR = &transcribe.Engine{Version: v2, Now: clk.Now}
	if _, err := pl.Retranscribe(ctx, "iv", segs); err != nil {
		t.Fatalf("Retranscribe: %v", err)
	}

	// Locked excerpt cannot be approved over.
	if _, err := pl.Approve(ctx, "iv", "f2"); !errors.Is(err, ErrLocked) {
		t.Fatalf("Approve err = %v, want ErrLocked", err)
	}

	f2, _ := pl.Repo.LoadFragment(ctx, "iv", "f2")
	if f2.Human.Text != "供应商延迟" || f2.Machine.Text == "" {
		t.Fatalf("locked excerpt or old evidence lost: %+v", f2)
	}
	if f2.Pending == nil {
		t.Fatal("new transcription should still be staged")
	}

	notices, err := pl.Repo.ListNotices(ctx, "iv", "f2")
	if err != nil || len(notices) != 1 {
		t.Fatalf("notices = %v, %v", notices, err)
	}
	if notices[0].Reason != domain.ReasonLowConfidenceLocked {
		t.Fatalf("notice reason = %q, want %q", notices[0].Reason, domain.ReasonLowConfidenceLocked)
	}
	if notices[0].OldText == "" || notices[0].OldText == notices[0].NewText {
		t.Fatalf("notice must capture old vs new text: %+v", notices[0])
	}
}

func TestNewSegmentIsUnreviewedAndDoesNotReplaceEvidence(t *testing.T) {
	pl, clk, segs := newTestPipeline(t)
	ingest(t, pl, segs)
	ctx := context.Background()

	extra := transcribe.AudioSegment{
		ID: "f3", Span: domain.Span{StartMS: 200, EndMS: 300},
		Anchor: domain.ChainAnchor{Topic: "T", Person: "R", Time: clk.Now()},
		Takes:  map[string][]string{v2: {"全新", "片段"}},
	}
	clk.Add(time.Hour)
	pl.ASR = &transcribe.Engine{Version: v2, Now: clk.Now}
	rep, err := pl.Retranscribe(ctx, "iv", append(segs, extra))
	if err != nil {
		t.Fatalf("Retranscribe: %v", err)
	}
	if len(rep.NewUnreviewed) != 1 || rep.NewUnreviewed[0] != "f3" {
		t.Fatalf("new segment report wrong: %+v", rep.NewUnreviewed)
	}
	f3, err := pl.Repo.LoadFragment(ctx, "iv", "f3")
	if err != nil {
		t.Fatal(err)
	}
	if f3.Status != domain.StatusPending {
		t.Fatalf("new fragment status = %q, want pending", f3.Status)
	}

	// Existing fragments remain active evidence.
	f1, _ := pl.Repo.LoadFragment(ctx, "iv", "f1")
	if f1.Status != domain.StatusActive {
		t.Fatalf("existing evidence must stay active, got %q", f1.Status)
	}
}
