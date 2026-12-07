package freshsync

import (
	"testing"
	"time"
)

func TestDelayedScheduleAndConfirmationStateMachine(t *testing.T) {
	at := time.Unix(1_765_152_000, 0).UTC()
	store := NewStore()
	store.Sources["source"] = &SourceState{
		Spec:             SourceSpec{ID: "source", ThresholdSeconds: 600},
		LastPublishedAt:  at,
		SnapshotRevision: 2,
		Snapshot: map[string]Record{
			"r1": {ID: "r1", Version: 2},
			"r2": {ID: "r2", Version: 1},
		},
	}
	downstream := NewDownstreamState("cron", "定时任务", KindCron, "source", at, 1, map[string]int64{"r1": 1})
	store.Downstreams["cron"] = downstream

	scheduled, err := store.ScheduleRefresh("cron", at, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if scheduled.RefreshStatus != RefreshScheduled || scheduled.ScheduledAt == nil {
		t.Fatalf("unexpected scheduled state: %+v", scheduled)
	}

	if _, err := store.ExecuteRefresh("cron", at.Add(time.Minute), "receipt-1"); err == nil {
		t.Fatal("early execution before scheduled due time must fail")
	}
	if downstream.HeldRevision != 1 || downstream.RefreshStatus != RefreshScheduled {
		t.Fatal("failed early execution must not change held copy or status")
	}

	if _, err := store.ConfirmRefresh("cron", at.Add(11*time.Minute), "owner", "receipt-1", ""); err == nil {
		t.Fatal("confirmation before delivery must fail")
	}

	if _, err := store.ExecuteRefresh("cron", at.Add(10*time.Minute), "receipt-1"); err != nil {
		t.Fatalf("execution after due time failed: %v", err)
	}
	if downstream.HeldRevision != 2 || downstream.RefreshStatus != RefreshDelivered {
		t.Fatalf("delivery did not update held revision: %+v", downstream)
	}

	confirmation, err := store.ConfirmRefresh("cron", at.Add(10*time.Minute+30*time.Second), "owner", "receipt-1", "ok")
	if err != nil {
		t.Fatalf("confirmation failed: %v", err)
	}
	if confirmation.ToRevision != 2 || confirmation.Operator != "owner" {
		t.Fatalf("unexpected confirmation: %+v", confirmation)
	}
	if downstream.RefreshStatus != RefreshConfirmed || downstream.Confirmation == nil {
		t.Fatalf("downstream should be confirmed: %+v", downstream)
	}
	if len(store.Confirmations) != 1 {
		t.Fatalf("confirmation was not retained: %d", len(store.Confirmations))
	}
}
