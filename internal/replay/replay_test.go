package replay

import (
	"testing"
	"time"

	"faultrca/internal/domain"
)

func TestReplayIsDeterministicAndTagged(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	seeds := []domain.LogRecord{
		{ID: "s1", DeviceID: "D1", BatchID: "B9", Shift: "S1", FaultCode: "F1"},
	}
	mock := NewMock()
	first := mock.Replay("B9", seeds, now)
	second := mock.Replay("B9", seeds, now)
	if len(first) == 0 {
		t.Fatal("expected synthetic records")
	}
	if len(first) != len(second) {
		t.Fatal("replay length differs across runs")
	}
	ids := map[string]bool{}
	for i, rec := range first {
		if rec != second[i] {
			t.Fatalf("replay is not deterministic at index %d", i)
		}
		if rec.Source != "mock_replay" {
			t.Fatalf("synthetic record must be tagged mock_replay, got %q", rec.Source)
		}
		if rec.BatchID != "B9" {
			t.Fatalf("replay must stay inside the anomalous batch, got %q", rec.BatchID)
		}
		ids[rec.ID] = true
	}
	if len(ids) != len(first) {
		t.Fatal("replay record ids must be unique")
	}
}

func TestIsAnomalousBatch(t *testing.T) {
	counts := map[string]int{"B1": 4, "B2": 4, "B3": 1, "B6": 11}
	got := IsAnomalousBatch(counts, 5)
	if !got["B6"] {
		t.Fatalf("B6 should be anomalous: %v", got)
	}
	if got["B3"] {
		t.Fatalf("low-volume B3 must not be flagged: %v", got)
	}

	// Absolute floor: a single batch in an empty-looking plant is not anomalous.
	small := IsAnomalousBatch(map[string]int{"B1": 2}, 5)
	if len(small) != 0 {
		t.Fatalf("minimum-count gate failed: %v", small)
	}
}
