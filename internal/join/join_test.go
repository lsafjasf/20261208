package join

import (
	"testing"

	"joinaudit/internal/model"
)

func rec(source, id, key string) model.Record {
	return model.Record{SourceID: source, RecordID: id, Key: key,
		Fields: map[string]any{"record_id": id}}
}

func TestLeftJoinFanoutEmptyKeysAndTraceability(t *testing.T) {
	left := []model.Record{
		rec("l", "L1", "K1"), rec("l", "L2", "K1"),
		rec("l", "L3", "K2"), rec("l", "L4", ""), rec("l", "L5", "K9"),
	}
	right := []model.Record{
		rec("r", "R1", "K1"), rec("r", "R2", "K1"),
		rec("r", "R3", ""), rec("r", "R4", "K3"),
	}

	res := Run(left, right, nil, "left")

	// K1 fanout 2x2=4 matched; K2 and K9 unmatched contribute 2; empty isolated.
	if res.MatchedRows != 4 || res.UnmatchedRows != 2 || res.EmptyKeyRows != 1 {
		t.Fatalf("counters wrong: %+v", res)
	}
	if len(res.Rows) != 6 {
		t.Fatalf("output rows = %d, want 6", len(res.Rows))
	}
	if len(res.Quarantined) != 1 || res.Quarantined[0].Status != StatusEmptyKey {
		t.Fatalf("empty key must be quarantined: %+v", res.Quarantined)
	}
	if res.FanoutByKey["K1"] != 4 {
		t.Fatalf("K1 fanout = %d, want 4", res.FanoutByKey["K1"])
	}

	for _, row := range res.Rows {
		if row.Left.RecordID == "" {
			t.Fatalf("matched row missing traceability: %+v", row)
		}
		if row.Status == StatusMatched && (row.Right == nil || row.Right.RecordID == "") {
			t.Fatalf("matched row missing right traceability: %+v", row)
		}
	}
}

func TestQuarantineExceptionRule(t *testing.T) {
	left := []model.Record{rec("l", "L1", "K1")}
	right := []model.Record{rec("r", "R1", "K1")}
	rules := map[string]model.ExceptionRule{
		"K1": {JoinKey: "K1", Action: "quarantine", Reason: "bad key", CreatedBy: "x"},
	}

	res := Run(left, right, rules, "left")
	if len(res.Rows) != 0 {
		t.Fatalf("quarantined join must emit no output rows, got %d", len(res.Rows))
	}
	if len(res.Quarantined) != 1 || res.Quarantined[0].Status != StatusQuarantined {
		t.Fatalf("expected quarantined exception row, got %+v", res.Quarantined)
	}
}

func TestFlagExceptionRuleKeepsRows(t *testing.T) {
	left := []model.Record{rec("l", "L1", "K1")}
	right := []model.Record{rec("r", "R1", "K1")}
	rules := map[string]model.ExceptionRule{
		"K1": {JoinKey: "K1", Action: "flag", Reason: "known fanout", CreatedBy: "x"},
	}

	res := Run(left, right, rules, "left")
	if len(res.Rows) != 1 || res.Rows[0].Status != StatusFlagged {
		t.Fatalf("flag rule must retain a flagged row, got %+v", res.Rows)
	}
}
