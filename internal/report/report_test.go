package report

import (
	"path/filepath"
	"testing"

	"drawingqa/internal/mockstore"
	"drawingqa/internal/verify"
)

func TestBuildAndWrite(t *testing.T) {
	store, err := mockstore.Open("../../data/mock")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	v := verify.New(store)
	builder := NewBuilder(v)

	proj := store.Project()
	q := v.Query(proj.ID, "建筑", "A-101", "R2")
	builder.AddFilter(q)

	rep := builder.Build(proj, v.VerifyAll())
	out := filepath.Join(t.TempDir(), "report.json")
	if err := Write(out, rep); err != nil {
		t.Fatalf("Write: %v", err)
	}

	got, err := Read(out)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got.Summary.Total != 6 || got.Summary.Invalid != 3 || got.Summary.Valid != 2 || got.Summary.Stale != 1 {
		t.Fatalf("摘要异常: %+v", got.Summary)
	}
	if len(got.DisciplineFilters) != 1 || len(got.DisciplineFilters[0].Rejected) != 2 {
		t.Fatal("专业过滤行或拒绝明细缺失")
	}
	if len(got.CoordTrace) != 6 {
		t.Fatalf("修订坐标追溯行 = %d, 期望 6", len(got.CoordTrace))
	}
	var invalidTrace, validTrace bool
	for _, row := range got.CoordTrace {
		if row.QAID == "QA-01" && row.Status == verify.StatusInvalid &&
			row.CitedCoord.X == 12000 && row.CurrentCoord == nil {
			invalidTrace = true
		}
		if row.QAID == "QA-02" && row.CurrentCoord != nil &&
			row.CurrentCoord.X == 24500 && row.Source != "" {
			validTrace = true
		}
	}
	if !invalidTrace || !validTrace {
		t.Fatal("旧坐标与现行坐标未在报告中并列追溯")
	}
	if len(got.TraceLog) == 0 || got.TraceLog[0].CodeLoc == "" {
		t.Fatal("追溯事件必须包含代码定位")
	}
}
