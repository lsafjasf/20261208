package engine_test

import (
	"testing"

	"outlierreview/internal/batchfix"
	"outlierreview/internal/domain"
	"outlierreview/internal/engine"
	"outlierreview/internal/evidence"
	"outlierreview/internal/mockdata"
	"outlierreview/internal/review"
	"outlierreview/internal/store"
)

func reopenStore(t *testing.T) (*store.Store, *domain.State) {
	t.Helper()
	st := store.New(t.TempDir())
	state, err := st.Load()
	if err != store.ErrNotFound {
		t.Fatalf("fresh store: %v", err)
	}
	state = domain.NewState()
	return st, state
}

func TestCandidateReviewAndReopenWorkflow(t *testing.T) {
	st, state := reopenStore(t)
	ds := mockdata.Dataset()

	report := engine.Ingest(state, ds.Records, "2026-12-08T00:00:00Z")
	if err := st.Save(state); err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"r10", "r11", "r12", "r13", "r14", "r15"} {
		if _, ok := state.Candidates[want]; !ok {
			t.Errorf("expected %s in candidate queue", want)
		}
	}

	// Reopening the JSON store must reconstruct the prior round for comparison.
	reloaded, err := st.Load()
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(reloaded.Candidates) != len(state.Candidates) {
		t.Fatalf("reloaded candidates = %d, want %d", len(reloaded.Candidates), len(state.Candidates))
	}
	if reloaded.History[0].Round != report.Round {
		t.Fatalf("history round = %d", reloaded.History[0].Round)
	}

	// A genuine extreme event is kept with a human reason and leaves the queue.
	if _, err := review.Confirm(reloaded, "r10", domain.DecisionKeep,
		"verified large order in source ledger", "2026-12-08T01:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(reloaded); err != nil {
		t.Fatal(err)
	}

	// Second ingestion of identical data must skip the confirmed record.
	second := engine.Ingest(reloaded, ds.Records, "2026-12-08T02:00:00Z")
	if !contains(second.ConfirmedSkipped, "r10") {
		t.Fatalf("r10 should be skipped as confirmed, got %v", second.ConfirmedSkipped)
	}
	if _, stillQueued := reloaded.Candidates["r10"]; stillQueued {
		t.Fatal("confirmed r10 must not remain a candidate")
	}

	// Batch repair must not touch the confirmed real extreme.
	outcomes := batchfix.Run(reloaded, 3, "2026-12-08T03:00:00Z")
	for _, o := range outcomes {
		if o.RecordID == "r10" {
			t.Fatal("batch fix must skip confirmed real extreme r10")
		}
	}
	if err := st.Save(reloaded); err != nil {
		t.Fatal(err)
	}

	// Changed source evidence reopens r10: candidate again, reason preserved,
	// old conclusion no longer active.
	changed := mockdata.DatasetWithChangedEvidence()
	third := engine.Ingest(reloaded, changed.Records, "2026-12-08T04:00:00Z")
	if !contains(third.Reopened, "r10") || !contains(third.Requeued, "r10") {
		t.Fatalf("r10 should reopen: %+v", third)
	}
	cand, ok := reloaded.Candidates["r10"]
	if !ok || !cand.Requeued {
		t.Fatal("r10 must be requeued with requeued flag")
	}
	conf := reloaded.Confirmations["r10"]
	if conf.Active {
		t.Fatal("old confirmation must be inactive after evidence change")
	}
	if conf.Reason != "verified large order in source ledger" {
		t.Fatalf("human reason must be preserved, got %q", conf.Reason)
	}
	if evidence.Changed(cand.Evidence, conf.EvidenceFP) == false {
		t.Fatal("evidence fingerprint should differ from confirmation basis")
	}
}

func TestBatchFixSkipsConfirmedAndIsIdempotent(t *testing.T) {
	_, state := reopenStore(t)
	ds := mockdata.Dataset()
	engine.Ingest(state, ds.Records, "2026-12-08T00:00:00Z")

	// Manually confirm the entry error r11; batch must leave it alone.
	if _, err := review.Confirm(state, "r11", domain.DecisionFix,
		"operator confirmed double keying", "2026-12-08T01:00:00Z"); err != nil {
		t.Fatal(err)
	}

	first := batchfix.Run(state, 2, "2026-12-08T02:00:00Z")
	for _, o := range first {
		if o.RecordID == "r11" {
			t.Fatal("confirmed record r11 must be skipped by batch fix")
		}
	}
	if _, fixed := state.AppliedFixes["r11"]; fixed {
		t.Fatal("r11 must not receive an automatic fix")
	}

	// A second run has nothing left to fix and never rewrites applied fixes.
	before := len(state.AppliedFixes)
	second := batchfix.Run(state, 3, "2026-12-08T03:00:00Z")
	for _, o := range second {
		if o.Action == batchfix.ActionFixed {
			t.Fatalf("second batch run should not re-fix %s", o.RecordID)
		}
	}
	if len(state.AppliedFixes) != before {
		t.Fatal("applied fixes changed on an idempotent rerun")
	}
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
