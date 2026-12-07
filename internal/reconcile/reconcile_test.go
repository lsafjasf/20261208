package reconcile

import (
	"testing"

	"nlqlineage/internal/model"
)

func TestCompareConflictBlocksPublish(t *testing.T) {
	rr := model.ReplayResult{
		CandidateID:  "q-mixed",
		TableValues:  map[string]float64{"华东": 100, "华南": 70},
		ChartValues:  map[string]float64{"华东": 120, "华南": 70},
		TableExplain: model.Explanation{Operation: "sum", Field: "net_amount"},
		ChartExplain: model.Explanation{Operation: "sum", Field: "gross_amount"},
	}
	rec := Compare(rr)
	if rec.Publishable {
		t.Fatal("口径与数值均冲突时不得发布")
	}
	if rec.CaliberMatch || rec.NumericConsistent {
		t.Fatal("口径与数值一致性标志应为 false")
	}
	if len(rec.Conflicts) != 1 || rec.Conflicts[0].Key != "华东" {
		t.Fatalf("未预期的冲突明细: %+v", rec.Conflicts)
	}
	if rec.Conflicts[0].Delta != 20 {
		t.Fatalf("差额应为 20，实际 %g", rec.Conflicts[0].Delta)
	}
}

func TestCompareSameCaliberPublishable(t *testing.T) {
	rr := model.ReplayResult{
		CandidateID:  "q-net",
		TableValues:  map[string]float64{"华东": 100},
		ChartValues:  map[string]float64{"华东": 100},
		TableExplain: model.Explanation{Operation: "sum", Field: "net_amount"},
		ChartExplain: model.Explanation{Operation: "sum", Field: "net_amount"},
	}
	rec := Compare(rr)
	if !rec.Publishable {
		t.Fatalf("同口径同数值应可发布，原因: %v", rec.Reasons)
	}
}

func TestCompareMissingKeyDetected(t *testing.T) {
	rr := model.ReplayResult{
		CandidateID:  "q-missing",
		TableValues:  map[string]float64{"华东": 100},
		ChartValues:  map[string]float64{"华东": 100, "华北": 45},
		TableExplain: model.Explanation{Operation: "sum", Field: "v"},
		ChartExplain: model.Explanation{Operation: "sum", Field: "v"},
	}
	rec := Compare(rr)
	if rec.NumericConsistent || rec.Publishable {
		t.Fatal("图多出键时应判定数值不一致并拦截")
	}
}
