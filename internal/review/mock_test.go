package review_test

import (
	"testing"

	"evidenceledger/internal/coverage"
	"evidenceledger/internal/domain"
	"evidenceledger/internal/review"
)

func TestMockGenerateIsDeterministic(t *testing.T) {
	report := coverage.Report{Metrics: []coverage.MetricAssessment{
		{Metric: domain.Metric{ID: "m2"}, Status: domain.MetricPending, GapStatus: domain.GapOpen,
			GapReasons: []string{"缺少证据"}},
		{Metric: domain.Metric{ID: "m1"}, Status: domain.MetricCovered, GapStatus: domain.GapClosed},
	}}

	mock := review.NewMock()
	first := mock.Generate(report)
	second := mock.Generate(report)

	if len(first) != 2 || first[0].MetricID != "m1" || first[0].Verdict != "pass" {
		t.Fatalf("mock 应按指标 ID 排序并给出确定性结论，得到 %#v", first)
	}
	if first[1].Verdict != "gap" || first[1].Message != "缺少证据" {
		t.Fatalf("待补指标应输出 gap 意见与缺口原因，得到 %#v", first[1])
	}
	for index := range first {
		if first[index] != second[index] {
			t.Fatal("本地 mock 重复执行必须生成完全一致的评审意见")
		}
	}
}
