package pipeline

import (
	"errors"
	"testing"

	"nlqlineage/internal/model"
)

func demoRequest() model.Request {
	return model.Request{
		ID:   "req-test",
		Text: "按地区统计销售额",
		Rows: []model.Row{
			{"region": "华东", "gross_amount": 120.0, "net_amount": 100.0},
			{"region": "华南", "gross_amount": 80.0, "net_amount": 70.0},
		},
		Candidates: []model.Candidate{
			{
				ID:               "q-mixed",
				Viz:              model.VizConfig{ChartType: "bar", Dimension: "region", Measure: "gross_amount", Aggregate: "sum", Title: "销售额"},
				TableExplanation: model.Explanation{Operation: "sum", Field: "net_amount"},
				ChartExplanation: model.Explanation{Operation: "sum", Field: "gross_amount"},
			},
			{
				ID:               "q-net",
				Viz:              model.VizConfig{ChartType: "bar", Dimension: "region", Measure: "net_amount", Aggregate: "sum", Title: "净收入"},
				TableExplanation: model.Explanation{Operation: "sum", Field: "net_amount"},
				ChartExplanation: model.Explanation{Operation: "sum", Field: "net_amount"},
			},
		},
	}
}

func TestEndToEndBlockPublishRollback(t *testing.T) {
	svc, err := OpenService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ingest, err := svc.Ingest(demoRequest())
	if err != nil {
		t.Fatal(err)
	}
	if len(ingest.Blocking) != 1 || ingest.Blocking[0].CandidateID != "q-mixed" {
		t.Fatalf("冲突候选应被标记拦截: %+v", ingest.Blocking)
	}

	_, err = svc.Decide(DecisionInput{LineageID: ingest.LineageID, ChosenCandidateID: "q-mixed"})
	var blocked *ErrBlocked
	if !errors.As(err, &blocked) {
		t.Fatalf("冲突候选发布应返回 ErrBlocked，实际 %v", err)
	}

	first, err := svc.Decide(DecisionInput{
		LineageID:         ingest.LineageID,
		ChosenCandidateID: "q-net",
		ChosenReason:      "统一净额口径",
		DecidedBy:         "tester",
	})
	if err != nil {
		t.Fatal(err)
	}
	b1 := first.Bundle
	if b1.Chart.Viz.Measure != "net_amount" || b1.Chart.QueryRef.Coord.Version != b1.Coord.Version {
		t.Fatal("查询版本必须与可视化配置绑定")
	}
	if len(b1.Query.CrossRefs) != 3 {
		t.Fatal("查询必须与表格、图、摘要互相对照")
	}
	if len(b1.Selection.RejectedCandidates) != 1 ||
		b1.Selection.RejectedCandidates[0].CandidateID != "q-mixed" {
		t.Fatal("必须保留另一候选未被采用的原因")
	}

	second, err := svc.Decide(DecisionInput{
		LineageID:         ingest.LineageID,
		ChosenCandidateID: "q-net",
		ChosenReason:      "再次发布",
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Bundle.Coord.Version <= b1.Coord.Version {
		t.Fatal("二次发布应产生新版本坐标")
	}

	record, err := svc.Rollback(ingest.LineageID, b1.Coord.Version, "测试回退")
	if err != nil {
		t.Fatal(err)
	}
	if len(record.WithdrawnVersions) != 1 || record.WithdrawnVersions[0] != second.Bundle.Coord.Version {
		t.Fatalf("回退应撤回后续整组结果: %+v", record.WithdrawnVersions)
	}

	state, err := svc.Lineage(ingest.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	if state.ActiveVersion != b1.Coord.Version {
		t.Fatalf("回退后活跃版本应为 v%d", b1.Coord.Version)
	}
	if state.Bundles[second.Bundle.Coord.Version].Status != StatusWithdrawn {
		t.Fatal("后续版本应标记为 withdrawn")
	}

	reopenedSvc, err := OpenService(svc.DataDir())
	if err != nil {
		t.Fatalf("重开账本应重建哈希链: %v", err)
	}
	reopenedState, err := reopenedSvc.Lineage(ingest.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	if reopenedState.ActiveVersion != b1.Coord.Version {
		t.Fatal("重开后活跃版本应保持回退结果")
	}
}
