package feedback

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func newTestEngine(t *testing.T) (*Engine, *fixedClock) {
	t.Helper()
	clock := &fixedClock{t: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)}
	engine, err := NewEngineWithClock(filepath.Join(t.TempDir(), "data"), clock)
	if err != nil {
		t.Fatalf("NewEngineWithClock: %v", err)
	}
	return engine, clock
}

func addActive(t *testing.T, e *Engine, id, person, group, text string) {
	t.Helper()
	if _, err := e.AddResponse(id, person, group, text, 1); err != nil {
		t.Fatalf("AddResponse %s: %v", id, err)
	}
}

func TestPolysemyExpansionIsLocalAndDeterministic(t *testing.T) {
	expander := NewMockExpander(nil)
	first := expander.Expand("The bank by the river is nice")
	second := expander.Expand("The bank by the river is nice")
	if len(first) != 1 || first[0] != "bank(river_bank)" {
		t.Fatalf("expected river_bank expansion, got %v", first)
	}
	if first[0] != second[0] {
		t.Fatalf("expansion not deterministic: %v vs %v", first, second)
	}
	money := expander.Expand("I need a bank loan for my account")
	if len(money) != 1 || money[0] != "bank(financial_bank)" {
		t.Fatalf("expected financial_bank expansion, got %v", money)
	}
	coder := NewCoder()
	topic, _, err := coder.Code("v1", "late delivery")
	if err != nil || topic != "delivery" {
		t.Fatalf("v1 coding expected delivery, got %q (%v)", topic, err)
	}
}

func TestWithdrawRemovesPersonFromTopicAndSentimentStats(t *testing.T) {
	e, clock := newTestEngine(t)
	addActive(t, e, "r1", "p1", "g1", "late delivery is terrible")
	addActive(t, e, "r2", "p2", "g1", "good service and smooth support")

	stats, _ := e.Stats("g1")
	if stats.Headcount != 2 || stats.ResponseCount != 2 {
		t.Fatalf("expected 2 persons/responses before withdraw, got %+v", stats)
	}

	clock.t = clock.t.Add(time.Hour)
	withdrawal, err := e.Withdraw("r1", "duplicate answer")
	if err != nil {
		t.Fatalf("Withdraw: %v", err)
	}
	if withdrawal.At != clock.t {
		t.Fatalf("withdrawal timestamp not preserved: %v", withdrawal.At)
	}

	stats, _ = e.Stats("g1")
	if stats.Headcount != 1 {
		t.Fatalf("headcount must drop to 1 after withdraw, got %d", stats.Headcount)
	}
	if stats.ResponseCount != 1 {
		t.Fatalf("response count must drop to 1, got %d", stats.ResponseCount)
	}
	if _, ok := stats.Sentiments["negative"]; ok {
		t.Fatalf("withdrawn negative answer must leave sentiment stats: %+v", stats.Sentiments)
	}
	if stats.Topics["delivery"] != 0 {
		t.Fatalf("withdrawn answer must not count toward delivery topic: %+v", stats.Topics)
	}
	// 权重表同步删除。
	for _, entry := range e.Weights() {
		if entry.ResponseID == "r1" {
			t.Fatal("weight row of withdrawn response must be removed")
		}
	}
}

func TestBlockedPersonCannotReenterAggregation(t *testing.T) {
	e, _ := newTestEngine(t)
	addActive(t, e, "r1", "p1", "g1", "good quality")
	if _, err := e.Withdraw("r1", "spam"); err != nil {
		t.Fatalf("Withdraw: %v", err)
	}
	_, err := e.AddResponse("r2", "p1", "g2", "brand new answer", 1)
	if !errors.Is(err, ErrPersonBlocked) {
		t.Fatalf("expected ErrPersonBlocked, got %v", err)
	}
	if _, blocked := e.IsBlocked("p1"); !blocked {
		t.Fatal("withdrawn person must remain blocked")
	}
	if _, ok := e.Stats("g2"); ok {
		t.Fatal("blocked re-entry must not create any group stats")
	}
}

func TestLockedGroupSkipsRecomputeAndBlocksRecode(t *testing.T) {
	e, _ := newTestEngine(t)
	addActive(t, e, "r1", "p1", "locked", "late delivery")
	addActive(t, e, "r2", "p2", "open", "late delivery")
	if err := e.LockGroup("locked"); err != nil {
		t.Fatalf("LockGroup: %v", err)
	}

	if _, err := e.Withdraw("r1", "test frozen group"); err != nil {
		t.Fatalf("Withdraw on locked group: %v", err)
	}
	stats, _ := e.Stats("locked")
	if stats.Headcount != 1 {
		t.Fatalf("locked group stats must stay frozen at pre-withdraw snapshot, got %+v", stats)
	}
	// 撤回本身仍然留痕并拉黑，只是不改变锁定组的冻结统计。
	if _, blocked := e.IsBlocked("p1"); !blocked {
		t.Fatal("withdrawal inside locked group must still block the person")
	}
	addActive(t, e, "r3", "p3", "locked", "broken quality item")
	if _, err := e.Recode("r3", "v1", "service", "neutral", "should fail"); !errors.Is(err, ErrGroupLocked) {
		t.Fatalf("expected ErrGroupLocked, got %v", err)
	}
	if err := e.UnlockGroup("locked"); err != nil {
		t.Fatalf("UnlockGroup: %v", err)
	}
	if stats, _ := e.Stats("locked"); stats.Headcount != 1 || stats.ResponseCount != 1 {
		t.Fatalf("after unlock stats reflect r1 withdrawn and r3 active, got %+v", stats)
	}

	if _, err := e.Recode("r2", "v1", "service", "neutral", "manual fix"); err != nil {
		t.Fatalf("Recode in unlocked group: %v", err)
	}

	// 审计中的重算范围必须体现锁定跳过。
	var foundSkipped bool
	for _, entry := range e.AuditLog() {
		for _, group := range entry.SkippedLocked {
			if group == "locked" {
				foundSkipped = true
			}
		}
	}
	if !foundSkipped {
		t.Fatal("audit log must record locked groups skipped by recompute")
	}
}
