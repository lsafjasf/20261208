package anchor

import (
	"testing"
	"time"

	"peerreview/internal/domain"
	"peerreview/internal/mock"
)

func TestDiffClassifiesRevisionAnchors(t *testing.T) {
	at := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	v1 := mock.InitialWork(at).Revisions[0]
	v2 := mock.RevisionV2(at)
	changes := Diff(v1, v2)
	if len(changes) != 4 {
		t.Fatalf("expected 4 anchor changes, got %d", len(changes))
	}
	got := map[string]Change{}
	for _, change := range changes {
		got[change.AnchorID] = change
	}
	if got["p-intro"].Kind != "unchanged" {
		t.Fatalf("p-intro kind=%s", got["p-intro"].Kind)
	}
	if got["p-analysis"].Kind != "modified" {
		t.Fatalf("p-analysis kind=%s", got["p-analysis"].Kind)
	}
	if got["p-conclusion"].Kind != "removed" {
		t.Fatalf("p-conclusion kind=%s", got["p-conclusion"].Kind)
	}
	if got["p-case"].Kind != "added" {
		t.Fatalf("p-case kind=%s", got["p-case"].Kind)
	}
}

func TestStaleKeepsUnchangedAnchorsValid(t *testing.T) {
	at := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	v1 := mock.InitialWork(at).Revisions[0]
	v2 := mock.RevisionV2(at)
	claims := Snapshot(v1, []string{"p-intro", "p-analysis", "p-conclusion"})
	stale := Stale(claims, v2)
	if len(stale) != 2 || stale[0] != "p-analysis" || stale[1] != "p-conclusion" {
		t.Fatalf("unexpected stale anchors: %v", stale)
	}
	snap, ok := ReviewSnapshot(v2, "p-intro")
	if !ok || snap.ContentHash != claims[0].ContentHash || snap.Version != 2 {
		t.Fatalf("unchanged paragraph snapshot mismatch: %+v", snap)
	}
}

func TestValidateSnapshotsReportsVersionDrift(t *testing.T) {
	at := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	v1 := mock.InitialWork(at).Revisions[0]
	v2 := mock.RevisionV2(at)
	claims := []domain.AnchorSnapshot{
		SnapshotOf(v1.Paragraphs[0], 1),
		SnapshotOf(v1.Paragraphs[1], 1),
		SnapshotOf(v1.Paragraphs[2], 1),
	}
	problems := ValidateSnapshots(claims, v2)
	if len(problems) != 2 || problems[0] != "p-analysis:content_changed" ||
		problems[1] != "p-conclusion:missing" {
		t.Fatalf("unexpected problems: %v", problems)
	}
}
