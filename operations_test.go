package feedback

import (
	"errors"
	"testing"
)

func TestRecalcScopeOnlyTouchesAffectedUnlockedGroup(t *testing.T) {
	e, _ := newTestEngine(t)
	addActive(t, e, "r1", "p1", "g1", "late delivery")
	addActive(t, e, "r2", "p2", "g2", "good service")

	before, _ := e.Stats("g2")
	if _, err := e.AddResponse("r3", "p3", "g1", "broken quality item", 2); err != nil {
		t.Fatalf("AddResponse: %v", err)
	}

	var addEntry AuditEntry
	for _, entry := range e.AuditLog() {
		if entry.Action == "add_response" && entry.ResponseID == "r3" {
			addEntry = entry
		}
	}
	if len(addEntry.RecalcScope) != 1 || addEntry.RecalcScope[0] != "g1" {
		t.Fatalf("new response must recalc only its group, got %v", addEntry.RecalcScope)
	}
	after, _ := e.Stats("g2")
	if after.ResponseCount != before.ResponseCount || after.Headcount != before.Headcount {
		t.Fatal("unaffected group stats changed")
	}

	g1, _ := e.Stats("g1")
	if g1.WeightTotal != 3 || g1.ResponseCount != 2 {
		t.Fatalf("weight/count mismatch after weighted add: %+v", g1)
	}
}

func TestRecodeKeepsHistoryAndReason(t *testing.T) {
	e, _ := newTestEngine(t)
	addActive(t, e, "r1", "p1", "g1", "late delivery")

	coding, err := e.Recode("r1", "v1", "service", "neutral", "reviewer reclassified topic")
	if err != nil {
		t.Fatalf("Recode: %v", err)
	}
	history, ok := e.CodingHistory("r1")
	if !ok || len(history) != 2 {
		t.Fatalf("expected two coding versions, got %d (ok=%v)", len(history), ok)
	}
	if history[0].Topic != "delivery" || history[1].Topic != "service" {
		t.Fatalf("old coding must remain viewable: %+v", history)
	}
	if history[1].Reason != "reviewer reclassified topic" {
		t.Fatalf("recode reason not stored: %q", coding.Reason)
	}
	stats, _ := e.Stats("g1")
	if stats.Topics["service"] != 1 || stats.Topics["delivery"] != 0 {
		t.Fatalf("stats must follow newest coding: %+v", stats.Topics)
	}
}

func TestUpgradeModelPreservesOldCodingsAndSkipsLocked(t *testing.T) {
	e, _ := newTestEngine(t)
	addActive(t, e, "r1", "p1", "g1", "late delivery with tracking courier")
	addActive(t, e, "r2", "p2", "g2", "late delivery with tracking courier")
	if err := e.LockGroup("g2"); err != nil {
		t.Fatalf("LockGroup: %v", err)
	}

	if err := e.UpgradeModel("v2", "topic model v2 rollout"); err != nil {
		t.Fatalf("UpgradeModel: %v", err)
	}
	if e.ModelVersion() != "v2" {
		t.Fatalf("model version not updated: %s", e.ModelVersion())
	}

	history, _ := e.CodingHistory("r1")
	if len(history) != 2 {
		t.Fatalf("upgraded response should keep v1 and add v2 coding, got %d", len(history))
	}
	if history[0].Version != "v1" || history[1].Version != "v2" {
		t.Fatalf("coding versions wrong: %+v", history)
	}
	if history[1].Topic != "logistics" {
		t.Fatalf("v2 should map delivery text to logistics, got %s", history[1].Topic)
	}

	g2, _ := e.Stats("g2")
	if g2.Topics["delivery"] != 1 {
		t.Fatalf("locked group must keep frozen v1 stats, got %+v", g2.Topics)
	}
	g1, _ := e.Stats("g1")
	if g1.Topics["logistics"] != 1 {
		t.Fatalf("unlocked group must recalc to v2 topics, got %+v", g1.Topics)
	}

	var upgrade AuditEntry
	for _, entry := range e.AuditLog() {
		if entry.Action == "upgrade_model" {
			upgrade = entry
		}
	}
	if upgrade.FromVersion != "v1" || upgrade.ToVersion != "v2" {
		t.Fatalf("upgrade audit versions wrong: %+v", upgrade)
	}
	if len(upgrade.SkippedLocked) != 1 || upgrade.SkippedLocked[0] != "g2" {
		t.Fatalf("locked group must be in skipped scope: %v", upgrade.SkippedLocked)
	}
	if err := e.UpgradeModel("v9", "bad"); !errors.Is(err, ErrUnknownVersion) {
		t.Fatalf("expected ErrUnknownVersion, got %v", err)
	}
}

func TestWithdrawnResponseHistoryStillViewable(t *testing.T) {
	e, _ := newTestEngine(t)
	addActive(t, e, "r1", "p1", "g1", "good quality product")
	if _, err := e.Withdraw("r1", "user requested deletion"); err != nil {
		t.Fatalf("Withdraw: %v", err)
	}
	history, ok := e.CodingHistory("r1")
	if !ok || len(history) != 1 {
		t.Fatalf("withdrawn response coding history must remain, got %d (ok=%v)", len(history), ok)
	}
	resp, ok := e.GetResponse("r1")
	if !ok || resp.Active {
		t.Fatalf("withdrawn response stays inactive but viewable: %+v ok=%v", resp, ok)
	}
	withdrawals := e.Withdrawals()
	if len(withdrawals) != 1 || withdrawals[0].Reason != "user requested deletion" {
		t.Fatalf("withdrawal record wrong: %+v", withdrawals)
	}
}
