package freshsync

import (
	"context"
	"testing"
	"time"
)

func TestMergeSnapshotUpsertsOnlyNewAndChanged(t *testing.T) {
	current := map[string]Record{
		"legacy":  {ID: "legacy", Version: 1, Checksum: "legacy"},
		"updated": {ID: "updated", Version: 1, Checksum: "old"},
		"stable":  {ID: "stable", Version: 1, Checksum: "same"},
	}
	payload := FetchPayload{
		SourceID: "source",
		Revision: 2,
		Records: []Record{
			{ID: "updated", Version: 2, Checksum: "new"},
			{ID: "stable", Version: 1, Checksum: "same"},
			{ID: "added", Version: 1, Checksum: "added"},
		},
	}

	result := mergeSnapshot(current, payload)

	assertStringSlice(t, result.Added, []string{"added"})
	assertStringSlice(t, result.Changed, []string{"updated"})
	assertStringSlice(t, result.Unchanged, []string{"stable"})
	assertStringSlice(t, result.Preserved, []string{"legacy"})

	if got := current["updated"].Version; got != 2 {
		t.Fatalf("updated version = %d, want 2", got)
	}
	if _, ok := current["legacy"]; !ok {
		t.Fatal("payload omitted legacy record but original snapshot must preserve it")
	}
	if _, ok := current["added"]; !ok {
		t.Fatal("new record was not merged")
	}
}

func TestSyncFailureDoesNotMutateSnapshotAndAnySourceCanBeDelayed(t *testing.T) {
	for _, sourceID := range []string{"source-a", "source-b"} {
		t.Run(sourceID, func(t *testing.T) {
			store := NewStore()
			store.Sources[sourceID] = &SourceState{
				Spec:             SourceSpec{ID: sourceID, ThresholdSeconds: 60},
				SnapshotRevision: 1,
				Snapshot: map[string]Record{
					"existing": {ID: "existing", Version: 1},
				},
			}
			fetcher := NewMockFetcher(FetchPayload{
				SourceID: sourceID,
				Revision: 2,
				Records:  []Record{{ID: "new", Version: 1}},
			})
			fetcher.SetDelay(sourceID, 30*time.Millisecond)

			receipt := store.SyncSource(context.Background(), fetcher, sourceID, SyncOptions{
				EventID:   "event-test",
				Attempt:   1,
				Timeout:   5 * time.Millisecond,
				StartedAt: time.Unix(1765152000, 0),
			})

			if receipt.Status != ReceiptFailed {
				t.Fatalf("status = %s, want failed", receipt.Status)
			}
			if receipt.Error == "" {
				t.Fatal("failed receipt must retain a failure reason")
			}
			source := store.Sources[sourceID]
			if source.SnapshotRevision != 1 {
				t.Fatalf("snapshot revision changed after fetch failure: got %d", source.SnapshotRevision)
			}
			if len(source.Snapshot) != 1 {
				t.Fatalf("snapshot size = %d, want 1 after failure", len(source.Snapshot))
			}
			if len(store.Receipts) != 1 || store.Receipts[0].Error == "" {
				t.Fatalf("failure receipt was not retained: %+v", store.Receipts)
			}
		})
	}
}

func assertStringSlice(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("slice = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("slice = %v, want %v", got, want)
		}
	}
}
