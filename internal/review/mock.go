package review

import (
	"fmt"
	"sort"

	"evidenceledger/internal/coverage"
	"evidenceledger/internal/domain"
)

// Opinion 是本地 mock 生成的一条评审意见。
type Opinion struct {
	MetricID string `json:"metricId"`
	Verdict  string `json:"verdict"` // pass / gap / reopen
	Message  string `json:"message"`
}

// MockReview 是纯本地、确定性的评审意见生成器，不访问网络。
// 真实评审服务未接入前，CLI 用它产出可复现的评审意见。
type MockReview struct{}

func NewMock() *MockReview { return &MockReview{} }

// Generate 根据覆盖报告逐项生成评审意见，指标按 ID 排序保证可复现。
func (MockReview) Generate(report coverage.Report) []Opinion {
	metrics := append([]coverage.MetricAssessment{}, report.Metrics...)
	sort.Slice(metrics, func(i, j int) bool {
		return metrics[i].Metric.ID < metrics[j].Metric.ID
	})

	opinions := []Opinion{}
	for _, assessment := range metrics {
		opinions = append(opinions, opinionFor(assessment))
	}
	return opinions
}

func opinionFor(assessment coverage.MetricAssessment) Opinion {
	switch {
	case len(assessment.ReopenedReasons) > 0:
		return Opinion{
			MetricID: assessment.Metric.ID,
			Verdict:  "reopen",
			Message:  fmt.Sprintf("附件版本替换导致签核依据失效：%s", assessment.ReopenedReasons[0]),
		}
	case assessment.Status == domain.MetricCovered && assessment.GapStatus == domain.GapClosed:
		return Opinion{
			MetricID: assessment.Metric.ID,
			Verdict:  "pass",
			Message:  fmt.Sprintf("有效证据 %d 处，全部主张有据，负责人已确认关闭缺口", len(assessment.ActiveRefs)),
		}
	default:
		reason := "指标停留在待补状态"
		if len(assessment.GapReasons) > 0 {
			reason = assessment.GapReasons[0]
		}
		return Opinion{
			MetricID: assessment.Metric.ID,
			Verdict:  "gap",
			Message:  reason,
		}
	}
}
