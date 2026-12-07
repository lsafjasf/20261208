package engine

import (
	"testing"
	"time"

	"faultrca/internal/domain"
	"faultrca/internal/replay"
	"faultrca/internal/store"
)

func newTestEngine(t *testing.T) (*Engine, *store.Store, time.Time) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)
	eng := New(st, replay.NewMock(), Config{
		WindowSize:     time.Hour,
		LowSampleMin:   3,
		AnomalyMinHits: 5,
		Now:            base.Add(2 * time.Hour),
	})
	return eng, st, base
}

func rec(id string, min int, device, batch, shift, code string, sev domain.Severity) domain.LogRecord {
	base := time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)
	return domain.LogRecord{
		ID: id, OccurredAt: base.Add(time.Duration(min) * time.Minute),
		DeviceID: device, BatchID: batch, Shift: shift,
		FaultCode: code, Severity: sev, Source: "line",
	}
}

func firstRoundRecords() []domain.LogRecord {
	return []domain.LogRecord{
		rec("L1", 5, "D1", "B1", "S1", "F1", domain.SeverityCritical),
		rec("L2", 20, "D1", "B1", "S1", "F1", domain.SeverityWarning),
		rec("L3", 70, "D1", "B1", "S1", "F1", domain.SeverityCritical),
		rec("L4", 10, "D2", "B2", "S2", "F1", domain.SeverityWarning),
		rec("L5", 30, "D2", "B2", "S2", "F1", domain.SeverityWarning),
		rec("L6", 50, "D2", "B2", "S2", "F1", domain.SeverityWarning),
		rec("L7", 15, "D3", "B3", "S1", "F9", domain.SeverityInfo),
	}
}

func TestLowSampleAndLeaderElection(t *testing.T) {
	eng, st, _ := newTestEngine(t)
	defer st.Close()
	rep, err := eng.RunRound(firstRoundRecords())
	if err != nil {
		t.Fatal(err)
	}
	keyLow := domain.CandidateKey{DeviceID: "D3", BatchID: "B3", Shift: "S1", FaultCode: "F9"}
	if rep.Statuses[keyLow] != domain.StatusLowSample {
		t.Fatalf("single-record combination must be low_sample, got %q", rep.Statuses[keyLow])
	}
	keyLeader := domain.CandidateKey{DeviceID: "D1", BatchID: "B1", Shift: "S1", FaultCode: "F1"}
	if rep.Statuses[keyLeader] != domain.StatusRootCause {
		t.Fatalf("D1/B1 should lead, got %q", rep.Statuses[keyLeader])
	}
}

func TestExclusionRetainedThenReincludedOnNewEvidence(t *testing.T) {
	eng, st, base := newTestEngine(t)
	defer st.Close()
	key := domain.CandidateKey{DeviceID: "D1", BatchID: "B1", Shift: "S1", FaultCode: "F1"}

	if _, err := eng.RunRound(firstRoundRecords()); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Exclude(key, "manual inspection ruled this out", "analyst"); err != nil {
		t.Fatal(err)
	}
	eng.SetNow(base.Add(3 * time.Hour))
	rep2, err := eng.RunRound(nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Statuses[key] != domain.StatusExcluded {
		t.Fatalf("excluded combination must stay excluded, got %q", rep2.Statuses[key])
	}

	eng.SetNow(base.Add(5 * time.Hour))
	rep3, err := eng.RunRound([]domain.LogRecord{
		rec("L8", 130, "D1", "B1", "S1", "F1", domain.SeverityCritical),
		rec("L9", 145, "D1", "B1", "S1", "F1", domain.SeverityCritical),
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep3.Statuses[key] != domain.StatusRootCause && rep3.Statuses[key] != domain.StatusReincluded {
		t.Fatalf("new evidence should re-include, got %q", rep3.Statuses[key])
	}

	snap, err := eng.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	var active, inactive int
	for _, exc := range snap.Exclusions {
		if exc.Key != key {
			continue
		}
		if exc.Active {
			active++
		} else {
			inactive++
			if exc.NewEvidence == "" {
				t.Fatal("closed exclusion must record the new evidence that re-opened it")
			}
		}
	}
	if active != 0 || inactive != 1 {
		t.Fatalf("expected 0 active / 1 retained exclusion, got %d/%d", active, inactive)
	}
}

func TestAnomalousBatchReplaysOnceAndBackfills(t *testing.T) {
	eng, st, base := newTestEngine(t)
	defer st.Close()
	if _, err := eng.RunRound(firstRoundRecords()); err != nil {
		t.Fatal(err)
	}
	eng.SetNow(base.Add(8 * time.Hour))

	var anomaly []domain.LogRecord
	for i := 0; i < 11; i++ {
		anomaly = append(anomaly, rec(
			"AB"+string(rune('A'+i)), 150+i*3, "D9", "B9", "S3", "F8", domain.SeverityCritical))
	}
	rep, err := eng.RunRound(anomaly)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Replayed) != 1 || rep.Replayed[0] != "B9" {
		t.Fatalf("B9 should replay once, got %v", rep.Replayed)
	}
	hasReplayBackfill := false
	for _, bf := range rep.Backfills {
		if bf.Origin == "mock_replay" {
			hasReplayBackfill = true
		}
	}
	if !hasReplayBackfill {
		t.Fatal("replay records must be registered as backfills")
	}

	// Re-running must not replay the same batch again.
	rep2, err := eng.RunRound(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep2.Replayed) != 0 {
		t.Fatalf("batch replayed twice: %v", rep2.Replayed)
	}
}

func TestVersionsAreAppendOnlyAndRepairsSurviveRounds(t *testing.T) {
	eng, st, base := newTestEngine(t)
	defer st.Close()
	repair := domain.RepairRecord{
		ID: "R1", DeviceID: "D1", BatchID: "B1", Shift: "S1",
		FaultCode: "F1", Action: "replace part",
		CompletedAt: base, RecordedAt: base,
	}
	if err := eng.AddRepair(repair); err != nil {
		t.Fatal(err)
	}
	for round := 0; round < 3; round++ {
		eng.SetNow(base.Add(time.Duration(2+round) * time.Hour))
		if _, err := eng.RunRound(nil); err != nil {
			t.Fatal(err)
		}
	}
	snap, err := eng.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Versions) != 3 {
		t.Fatalf("expected 3 append-only versions, got %d", len(snap.Versions))
	}
	for i, v := range snap.Versions {
		if v.Version != i+1 || v.Round != i+1 {
			t.Fatalf("version numbering broken at index %d: %+v", i, v)
		}
	}
	if len(snap.Repairs) != 1 || snap.Repairs[0] != repair {
		t.Fatalf("completed repair was rewritten: %+v", snap.Repairs)
	}
}

func TestLateArrivalIsBackfilled(t *testing.T) {
	eng, st, base := newTestEngine(t)
	defer st.Close()
	if _, err := eng.RunRound(firstRoundRecords()); err != nil {
		t.Fatal(err)
	}
	eng.SetNow(base.Add(4 * time.Hour))
	// Event time is earlier than the round-1 event horizon.
	late := rec("LATE", 2, "D2", "B2", "S2", "F1", domain.SeverityWarning)
	rep, err := eng.RunRound([]domain.LogRecord{late})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, bf := range rep.Backfills {
		if bf.RecordID == "LATE" && bf.Origin == "late_arrival" {
			found = true
		}
	}
	if !found {
		t.Fatalf("late record must produce a backfill entry: %+v", rep.Backfills)
	}
}
