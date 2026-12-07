package track

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixedClock() *FakeClock {
	return NewFakeClock(time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC))
}

func TestJoinKeepsEveryOriginalRowWithVersionedLineage(t *testing.T) {
	ds := MockDataset()
	rs := Join(ds, "join-v1", time.Now())

	if rs.Complete {
		t.Fatalf("expected incomplete join due to missing child, got complete=true")
	}
	if len(rs.Missing) != 1 || rs.Missing[0].ExpectedChildRef.RecordID != "ITM-5" {
		t.Fatalf("expected single missing ITM-5, got %+v", rs.Missing)
	}
	if len(rs.Rows) != len(ds.Children) {
		t.Fatalf("expected %d joined rows (one per child), got %d", len(ds.Children), len(rs.Rows))
	}

	ord1001Rows := 0
	for _, row := range rs.Rows {
		if row.JoinVersion != "join-v1" || row.Lineage.JoinVersion != "join-v1" {
			t.Fatalf("join version missing on row/lineage: %+v", row)
		}
		if len(row.Lineage.Sources) != 2 {
			t.Fatalf("expected per-row parent+child sources, got %d", len(row.Lineage.Sources))
		}
		if row.Lineage.Parent.Source != "mock/orders.csv" ||
			row.Lineage.Child.Source != "mock/order_items.csv" {
			t.Fatalf("lineage must keep pointing at original records: %+v", row.Lineage)
		}
		if row.ParentID == "ORD-1001" {
			ord1001Rows++
		}
	}
	if ord1001Rows != 2 {
		t.Fatalf("one-to-many must keep both ORD-1001 rows, got %d", ord1001Rows)
	}
}

func TestSummaryHaltsWhenIncomplete(t *testing.T) {
	ds := MockDataset()
	rs := Join(ds, "join-v1", time.Now())
	summary := Summarize(rs)

	if !summary.Halted || summary.Complete {
		t.Fatalf("expected halted incomplete summary, got %+v", summary)
	}
	if summary.ParentAmountTotal != 0 || summary.ChildQtyTotal != 0 {
		t.Fatalf("halted summary must not produce totals, got %+v", summary)
	}
	if len(summary.Evidence) != 0 {
		t.Fatalf("halted summary must not produce evidence rows")
	}
}

func TestSummaryAvoidsInflationFromDuplicateRows(t *testing.T) {
	ds := MockDataset()
	ds.Expected = nil
	rs := Join(ds, "join-v2", time.Now())
	if !rs.Complete {
		t.Fatalf("expected complete join after clearing expected links")
	}

	summary := Summarize(rs)
	if summary.DistinctParentCount != 3 {
		t.Fatalf("expected 3 distinct parents, got %d", summary.DistinctParentCount)
	}
	// 100 + 250 + 400，按去重父行求和。
	if summary.ParentAmountTotal != 750 {
		t.Fatalf("expected distinct parent total 750, got %d", summary.ParentAmountTotal)
	}
	// 若把一对多产生的重复父行逐行相加：100*2 + 250*2 + 400 = 1100。
	if summary.InflatedParentAmountOnDupRows != 1100 {
		t.Fatalf("expected inflated baseline 1100, got %d", summary.InflatedParentAmountOnDupRows)
	}
	if summary.InflatedParentAmountOnDupRows <= summary.ParentAmountTotal {
		t.Fatalf("inflated figure must expose the amplification risk")
	}
	if len(summary.Evidence) != len(rs.Rows) {
		t.Fatalf("evidence must be attached per joined row")
	}
	// 子表数量本就按行累计：2+5+1+3+4 = 15。
	if summary.ChildQtyTotal != 15 {
		t.Fatalf("expected child qty total 15, got %d", summary.ChildQtyTotal)
	}
}

func TestCorrectionRequiresOriginalRowIDAndKeepsOldValue(t *testing.T) {
	ds := MockDataset()
	store := NewChildStore(ds.Children)
	audit := NewAuditService(store)
	at := time.Date(2026, 12, 8, 2, 0, 0, 0, time.UTC)

	missingRef := ds.MissingChildRefs()[0]
	if _, err := audit.InsertChild("batch", ChildRecord{Ref: RecordRef{}}, "x", at); err != ErrOriginalRowRequired {
		t.Fatalf("expected ErrOriginalRowRequired, got %v", err)
	}

	change, err := audit.InsertChild("batch", ChildRecord{
		Ref:      missingRef,
		ParentID: "ORD-1003",
		Qty:      7,
	}, "restore", at)
	if err != nil {
		t.Fatalf("insert failed: %v", err)
	}
	if change.OldValue != nil || change.NewValue == nil || *change.NewValue != "7" {
		t.Fatalf("insert must retain null old value and new value, got %+v", change)
	}
	if change.OriginalRowID != missingRef.Key() {
		t.Fatalf("change must carry original row id, got %q", change.OriginalRowID)
	}

	item1 := ds.Children[0].Ref
	update, err := audit.UpdateQty("batch", item1, 9, "fix qty", at.Add(time.Minute))
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if update.OldValue == nil || *update.OldValue != "2" {
		t.Fatalf("update must retain old value 2, got %+v", update)
	}
	if update.NewValue == nil || *update.NewValue != "9" {
		t.Fatalf("update must record new value 9, got %+v", update)
	}
}

func TestBatchRollbackRestoresOldValuesAndKeepsAudit(t *testing.T) {
	ds := MockDataset()
	store := NewChildStore(ds.Children)
	audit := NewAuditService(store)

	missingRef := ds.MissingChildRefs()[0]
	at := time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)
	if _, err := audit.InsertChild("fix", ChildRecord{
		Ref: missingRef, ParentID: "ORD-1003", Qty: 7,
	}, "restore", at); err != nil {
		t.Fatal(err)
	}

	rollbacks, err := audit.RollbackBatch("fix", "undo", "undo batch", at.Add(time.Minute))
	if err != nil {
		t.Fatalf("rollback failed: %v", err)
	}
	if len(rollbacks) != 1 {
		t.Fatalf("expected one rollback change, got %d", len(rollbacks))
	}
	rb := rollbacks[0]
	if rb.Reverses == "" || rb.OldValue == nil || *rb.OldValue != "7" {
		t.Fatalf("rollback must keep old value and link reversed change, got %+v", rb)
	}
	for _, child := range store.List() {
		if child.Ref.Key() == missingRef.Key() {
			t.Fatalf("inserted row must be removed after rollback")
		}
	}

	history := audit.History()
	if len(history) != 2 {
		t.Fatalf("audit trail must retain both correction and rollback, got %d", len(history))
	}
}

func TestPipelineWritesJSONPointingAtOriginalRecords(t *testing.T) {
	ds := MockDataset()
	result, err := RunPipeline(ds, func() TimeSource { return fixedClock() })
	if err != nil {
		t.Fatalf("pipeline failed: %v", err)
	}

	if result.InitialJoin.Complete || !result.Rejoin.Complete || result.FinalJoin.Complete {
		t.Fatalf("expected incomplete -> complete -> incomplete lifecycle, got %v/%v/%v",
			result.InitialJoin.Complete, result.Rejoin.Complete, result.FinalJoin.Complete)
	}
	if result.InitialSummary.Halted != true || result.RejoinSummary.Halted {
		t.Fatalf("summary halt state mismatch")
	}
	if len(result.Rejoin.Rows) != len(ds.Children)+1 {
		t.Fatalf("rejoin must include restored child row, got %d", len(result.Rejoin.Rows))
	}
	if len(result.FinalJoin.Rows) != len(ds.Children) {
		t.Fatalf("final join after rollback must match original rows, got %d", len(result.FinalJoin.Rows))
	}
	if len(result.AuditTrail) != 2 {
		t.Fatalf("expected correction + rollback in audit trail, got %d", len(result.AuditTrail))
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "tracking.json")
	if err := WriteJSON(path, result); err != nil {
		t.Fatalf("write json: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read json: %v", err)
	}
	var decoded TrackingFile
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if !strings.Contains(string(data), "mock/order_items.csv") ||
		!strings.Contains(string(data), "ITM-5") {
		t.Fatalf("json must keep pointing at original source rows")
	}
	if decoded.RejoinSummary.ParentAmountTotal != 750 {
		t.Fatalf("decoded total mismatch: %d", decoded.RejoinSummary.ParentAmountTotal)
	}
}
