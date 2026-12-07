package feedback

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestStateAndAuditPersistAcrossRestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	clock := &fixedClock{t: time.Date(2026, 12, 8, 8, 0, 0, 0, time.UTC)}

	engine, err := NewEngineWithClock(dir, clock)
	if err != nil {
		t.Fatalf("NewEngineWithClock: %v", err)
	}
	addActive(t, engine, "r1", "p1", "g1", "late delivery")
	clock.t = clock.t.Add(30 * time.Minute)
	if _, err := engine.Withdraw("r1", "duplicate"); err != nil {
		t.Fatalf("Withdraw: %v", err)
	}

	reopened, err := NewEngineWithClock(dir, WallClock{})
	if err != nil {
		t.Fatalf("reopen engine: %v", err)
	}
	withdrawals := reopened.Withdrawals()
	if len(withdrawals) != 1 || !withdrawals[0].At.Equal(clock.t) {
		t.Fatalf("withdrawal timestamp must survive restart: %+v", withdrawals)
	}
	if _, blocked := reopened.IsBlocked("p1"); !blocked {
		t.Fatal("blocklist must survive restart")
	}
	stats, ok := reopened.Stats("g1")
	if !ok || stats.Headcount != 0 {
		t.Fatalf("recomputed stats after restart wrong: %+v ok=%v", stats, ok)
	}
	audit := reopened.AuditLog()
	if len(audit) != 2 {
		t.Fatalf("audit log must persist both entries, got %d", len(audit))
	}
	if audit[1].Action != "withdraw" || audit[1].Reason != "duplicate" ||
		len(audit[1].RecalcScope) != 1 || audit[1].RecalcScope[0] != "g1" {
		t.Fatalf("withdraw audit content wrong: %+v", audit[1])
	}
}

func TestCodingAndWeightTablesStayInSync(t *testing.T) {
	e, _ := newTestEngine(t)
	addActive(t, e, "r1", "p1", "g1", "good quality")
	if _, err := e.AddResponse("r2", "p2", "g1", "bad packaging", 3); err != nil {
		t.Fatalf("AddResponse r2: %v", err)
	}

	weights := e.Weights()
	if len(weights) != 2 {
		t.Fatalf("weight table should mirror active responses, got %d", len(weights))
	}
	var total float64
	for _, entry := range weights {
		total += entry.Weight
	}
	stats, _ := e.Stats("g1")
	if total != stats.WeightTotal {
		t.Fatalf("weight table total %.2f != stats %.2f", total, stats.WeightTotal)
	}

	if _, err := e.Withdraw("r2", "weight removed"); err != nil {
		t.Fatalf("Withdraw: %v", err)
	}
	for _, entry := range e.Weights() {
		if entry.ResponseID == "r2" {
			t.Fatal("weight row must be deleted together with coding entry")
		}
	}
	remaining, _ := e.Stats("g1")
	if remaining.WeightTotal != 1 {
		t.Fatalf("stats weight must update after sync delete, got %.2f", remaining.WeightTotal)
	}
}

func TestInvalidInputsRejected(t *testing.T) {
	e, _ := newTestEngine(t)
	if _, err := e.AddResponse("", "p1", "g1", "text", 1); err == nil {
		t.Fatal("empty response id must be rejected")
	}
	if _, err := e.AddResponse("r1", "p1", "g1", "", 1); err == nil {
		t.Fatal("empty text must be rejected")
	}
	if _, err := e.Withdraw("missing", "reason"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if _, err := e.Withdraw("r1", ""); err == nil {
		t.Fatal("withdraw without reason must be rejected")
	}
}
