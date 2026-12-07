package aggregate

import (
	"testing"
	"time"

	"faultrca/internal/domain"
)

func sampleTime(min int) time.Time {
	return time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC).
		Add(time.Duration(min) * time.Minute)
}

func TestAggregateGroupsByWindowAndKey(t *testing.T) {
	now := sampleTime(120)
	agg := New(Config{WindowSize: time.Hour, Now: now})
	records := []domain.LogRecord{
		{ID: "a1", OccurredAt: sampleTime(5), DeviceID: "D1", BatchID: "B1", Shift: "S1", FaultCode: "F1", Severity: domain.SeverityWarning},
		{ID: "a2", OccurredAt: sampleTime(70), DeviceID: "D1", BatchID: "B1", Shift: "S1", FaultCode: "F1", Severity: domain.SeverityCritical},
		{ID: "b1", OccurredAt: sampleTime(10), DeviceID: "D2", BatchID: "B2", Shift: "S2", FaultCode: "F2", Severity: domain.SeverityInfo},
	}
	candidates := agg.Aggregate(records, nil)
	if len(candidates) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(candidates))
	}
	first := candidates[0]
	if first.Key.DeviceID != "D1" || first.Count != 2 {
		t.Fatalf("unexpected leading candidate: %+v", first)
	}
	if len(first.Windows) != 2 || first.Critical != 1 {
		t.Fatalf("window/critical aggregation wrong: %+v", first.Windows)
	}
	// Deterministic ordering: higher score first.
	if candidates[0].Score < candidates[1].Score {
		t.Fatalf("candidates not ordered by score: %f < %f",
			candidates[0].Score, candidates[1].Score)
	}
}

func TestAggregateMarksBackfilledCandidates(t *testing.T) {
	agg := New(Config{Now: sampleTime(120)})
	records := []domain.LogRecord{
		{ID: "x1", OccurredAt: sampleTime(5), DeviceID: "D1", BatchID: "B1", Shift: "S1", FaultCode: "F1", Severity: domain.SeverityWarning},
		{ID: "x2", OccurredAt: sampleTime(9), DeviceID: "D1", BatchID: "B1", Shift: "S1", FaultCode: "F1", Severity: domain.SeverityWarning},
	}
	candidates := agg.Aggregate(records, map[string]bool{"x2": true})
	if !candidates[0].Backfilled {
		t.Fatalf("candidate containing a backfilled record must be flagged")
	}
}

func TestWindowAlignmentIsUTC(t *testing.T) {
	agg := New(Config{WindowSize: 30 * time.Minute, Now: sampleTime(120)})
	ws := agg.windowStart(sampleTime(47))
	want := time.Date(2026, 12, 8, 6, 30, 0, 0, time.UTC)
	if !ws.Equal(want) {
		t.Fatalf("window start = %s, want %s", ws, want)
	}
}
