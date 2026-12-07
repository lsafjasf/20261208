package coverage_test

import (
	"testing"
	"time"

	"evidenceledger/internal/coverage"
	"evidenceledger/internal/domain"
)

func baseRegistry() *domain.Registry {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	return &domain.Registry{
		Metrics: []domain.Metric{
			{ID: "m1", ClauseID: "c1", Name: "指标一", Owner: "owner-a"},
			{ID: "m2", ClauseID: "c1", Name: "指标二", Owner: "owner-a"},
			{ID: "m3", ClauseID: "c1", Name: "指标三", Owner: "owner-a"},
		},
		Claims: []domain.Claim{
			{ID: "claim-1", MetricID: "m1", Text: "有据主张"},
			{ID: "claim-2", MetricID: "m2", Text: "仅摘要主张", InSummary: true},
			{ID: "claim-3", MetricID: "m3", Text: "附件主张"},
		},
		Sections: []domain.Section{{ID: "s1", Number: "1.1", Title: "章节一"}},
		Attachments: []domain.Attachment{{
			ID: "att1", Name: "附件一",
			Versions: []domain.AttachmentVersion{
				{Version: "v1", UploadedAt: now, Superseded: true},
				{Version: "v2", UploadedAt: now, Superseded: false},
			},
		}},
		Evidence: []domain.EvidenceRef{
			{ID: "e1", MetricID: "m1", ClaimID: "claim-1", Kind: domain.EvidenceSection,
				SectionID: "s1", SectionRelation: "章节 1.1 直接支撑指标 m1"},
			{ID: "e2", MetricID: "m3", ClaimID: "claim-3", Kind: domain.EvidenceAttachment,
				AttachmentID: "att1", Version: "v1", SectionRelation: "旧版本附件章节关系"},
			{ID: "e3", MetricID: "m3", ClaimID: "claim-3", Kind: domain.EvidenceAttachment,
				AttachmentID: "att1", Version: "v2", SectionRelation: "新版本附件章节关系"},
		},
	}
}

func findMetric(t *testing.T, report coverage.Report, metricID string) coverage.MetricAssessment {
	t.Helper()
	for _, assessment := range report.Metrics {
		if assessment.Metric.ID == metricID {
			return assessment
		}
	}
	t.Fatalf("报告中缺少指标 %s", metricID)
	return coverage.MetricAssessment{}
}

func TestSummaryOnlyClaimIsNotEvidence(t *testing.T) {
	report := coverage.Evaluate(baseRegistry())
	assessment := findMetric(t, report, "m2")

	if assessment.Status != domain.MetricPending || assessment.GapStatus != domain.GapOpen {
		t.Fatalf("仅摘要主张必须停留在待补状态，得到 status=%s gap=%s", assessment.Status, assessment.GapStatus)
	}
	if len(assessment.Claims) != 1 || assessment.Claims[0].Substantiated {
		t.Fatal("摘要中的表述不能算作有证据")
	}
}

func TestSupersededAttachmentReferenceExcludedButKept(t *testing.T) {
	report := coverage.Evaluate(baseRegistry())
	assessment := findMetric(t, report, "m3")

	if len(assessment.ExcludedRefs) != 1 {
		t.Fatalf("旧附件引用应保留为失效记录，得到 %d 条", len(assessment.ExcludedRefs))
	}
	excluded := assessment.ExcludedRefs[0]
	if excluded.Ref.ID != "e2" || excluded.Code != coverage.ExcludeVersionSuperseded {
		t.Fatalf("失效原因应为版本替换，得到 %#v", excluded)
	}
	if len(assessment.ActiveRefs) != 1 || assessment.ActiveRefs[0].ID != "e3" {
		t.Fatal("只有当前版本 v2 的引用计入覆盖")
	}
}

func TestMultipleEvidenceKeepsSeparateRelations(t *testing.T) {
	registry := baseRegistry()
	registry.Evidence = append(registry.Evidence,
		domain.EvidenceRef{ID: "e4", MetricID: "m1", ClaimID: "claim-1",
			Kind: domain.EvidenceAttachment, AttachmentID: "att1", Version: "v2",
			SectionRelation: "附件 v2 从配置角度分别说明同一指标"},
	)

	report := coverage.Evaluate(registry)
	assessment := findMetric(t, report, "m1")
	if len(assessment.ActiveRefs) != 2 {
		t.Fatalf("同一指标多处证据应分别保留，得到 %d 处", len(assessment.ActiveRefs))
	}
	if assessment.ActiveRefs[0].SectionRelation == assessment.ActiveRefs[1].SectionRelation {
		t.Fatal("每处证据必须分别说明章节关系")
	}
}

func TestGapStaysOpenUntilOwnerConfirms(t *testing.T) {
	registry := baseRegistry()
	report := coverage.Evaluate(registry)
	assessment := findMetric(t, report, "m1")
	if assessment.Status != domain.MetricPending {
		t.Fatal("证据齐备但负责人未确认时，指标必须保持待补")
	}

	registry.SignOffs = append(registry.SignOffs, domain.SignOff{
		ID: "so1", MetricID: "m1", Owner: "owner-a", Decision: "approved",
		BasisRefs: []string{"e1"}, Confirmed: false,
	})
	report = coverage.Evaluate(registry)
	assessment = findMetric(t, report, "m1")
	if assessment.GapStatus != domain.GapOpen {
		t.Fatal("未确认（confirmed=false）的签核不能关闭缺口")
	}

	registry.SignOffs[0].Confirmed = true
	report = coverage.Evaluate(registry)
	assessment = findMetric(t, report, "m1")
	if assessment.Status != domain.MetricCovered || assessment.GapStatus != domain.GapClosed {
		t.Fatalf("负责人确认后应关闭缺口，得到 status=%s gap=%s", assessment.Status, assessment.GapStatus)
	}
}

func TestConfirmedGapReopensWhenBasisGoesStale(t *testing.T) {
	registry := baseRegistry()
	registry.Evidence = append(registry.Evidence, domain.EvidenceRef{
		ID: "e5", MetricID: "m3", ClaimID: "claim-3", Kind: domain.EvidenceSection,
		SectionID: "s1", SectionRelation: "章节 1.1 从流程角度分别支撑指标 m3",
	})
	registry.SignOffs = []domain.SignOff{{
		ID: "so3", MetricID: "m3", Owner: "owner-a", Decision: "approved",
		BasisRefs: []string{"e3"}, Confirmed: true,
	}}
	report := coverage.Evaluate(registry)
	if findMetric(t, report, "m3").GapStatus != domain.GapClosed {
		t.Fatal("确认且依据有效时缺口应关闭")
	}

	for index := range registry.Attachments[0].Versions {
		registry.Attachments[0].Versions[index].Superseded = true
	}
	registry.Attachments[0].Versions = append(registry.Attachments[0].Versions,
		domain.AttachmentVersion{Version: "v3", UploadedAt: time.Now(), Superseded: false})

	report = coverage.Evaluate(registry)
	assessment := findMetric(t, report, "m3")
	if assessment.GapStatus != domain.GapOpen || len(assessment.ReopenedReasons) == 0 {
		t.Fatal("签核依据随附件替换失效后，缺口必须重新打开")
	}
}
