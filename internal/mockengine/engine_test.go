package mockengine

import (
	"testing"
	"time"

	"nlqlineage/internal/model"
)

func sampleRows() []model.Row {
	return []model.Row{
		{"region": "华东", "gross_amount": 120.0, "net_amount": 100.0},
		{"region": "华东", "gross_amount": 30.0, "net_amount": 20.0},
		{"region": "华南", "gross_amount": 80.0, "net_amount": 70.0},
	}
}

func TestReplayGroupsAndSums(t *testing.T) {
	cand := model.Candidate{
		ID:               "q1",
		Viz:              model.VizConfig{Dimension: "region"},
		TableExplanation: model.Explanation{Operation: "sum", Field: "net_amount"},
		ChartExplanation: model.Explanation{Operation: "sum", Field: "gross_amount"},
	}
	rr, err := Replay(cand, sampleRows(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if rr.TableValues["华东"] != 120 {
		t.Fatalf("华东净额合计应为 120，实际 %g", rr.TableValues["华东"])
	}
	if rr.ChartValues["华东"] != 150 {
		t.Fatalf("华东毛额合计应为 150，实际 %g", rr.ChartValues["华东"])
	}
	if rr.ChartValues["华南"] != 80 {
		t.Fatalf("华南毛额合计应为 80，实际 %g", rr.ChartValues["华南"])
	}
}

func TestReplayAvg(t *testing.T) {
	cand := model.Candidate{
		ID:               "q2",
		Viz:              model.VizConfig{Dimension: "region"},
		TableExplanation: model.Explanation{Operation: "avg", Field: "net_amount"},
		ChartExplanation: model.Explanation{Operation: "avg", Field: "net_amount"},
	}
	rr, err := Replay(cand, sampleRows(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if rr.TableValues["华东"] != 60 {
		t.Fatalf("华东净额均值应为 60，实际 %g", rr.TableValues["华东"])
	}
}

func TestReplayMissingFieldErrors(t *testing.T) {
	cand := model.Candidate{
		ID:               "q3",
		Viz:              model.VizConfig{Dimension: "region"},
		TableExplanation: model.Explanation{Operation: "sum", Field: "ghost"},
		ChartExplanation: model.Explanation{Operation: "sum", Field: "ghost"},
	}
	if _, err := Replay(cand, sampleRows(), time.Now()); err == nil {
		t.Fatal("缺失度量字段应返回错误")
	}
}
