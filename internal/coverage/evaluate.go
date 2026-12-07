package coverage

import (
	"fmt"
	"sort"

	"evidenceledger/internal/domain"
)

// ExclusionCode 说明一条证据引用为何不计入覆盖。
type ExclusionCode string

const (
	ExcludeSummaryOnly       ExclusionCode = "summary_only"             // 仅有摘要表述，无具体章节/附件
	ExcludeSectionMissing    ExclusionCode = "section_missing"          // 引用的章节不存在
	ExcludeAttachmentMiss    ExclusionCode = "attachment_missing"       // 引用的附件不存在
	ExcludeVersionSuperseded ExclusionCode = "attachment_version_stale" // 附件版本已被替换，旧引用不计入覆盖
	ExcludeClaimMissing      ExclusionCode = "claim_missing"            // 引用指向的主张不存在
	ExcludeRelationMissing   ExclusionCode = "relation_missing"         // 未说明章节关系
)

// ExcludedEvidence 保留旧引用及其排除原因；旧引用不删除，只是不计入覆盖。
type ExcludedEvidence struct {
	Ref    domain.EvidenceRef `json:"ref"`
	Code   ExclusionCode      `json:"code"`
	Detail string             `json:"detail"`
}

// ClaimAssessment 是单项主张的有据判断。
type ClaimAssessment struct {
	Claim         domain.Claim         `json:"claim"`
	Substantiated bool                 `json:"substantiated"`
	ActiveRefs    []domain.EvidenceRef `json:"activeRefs"`
	Reasons       []string             `json:"reasons,omitempty"`
}

// MetricAssessment 是单个指标的覆盖结论。
type MetricAssessment struct {
	Metric          domain.Metric        `json:"metric"`
	Status          domain.MetricStatus  `json:"status"`
	GapStatus       domain.GapStatus     `json:"gapStatus"`
	ActiveRefs      []domain.EvidenceRef `json:"activeRefs"`
	ExcludedRefs    []ExcludedEvidence   `json:"excludedRefs"`
	Claims          []ClaimAssessment    `json:"claims"`
	GapReasons      []string             `json:"gapReasons,omitempty"`
	ClosedBy        *domain.SignOff      `json:"closedBy,omitempty"`
	ReopenedReasons []string             `json:"reopenedReasons,omitempty"`
}

// Report 是一次覆盖评估的完整结果。
type Report struct {
	Metrics []MetricAssessment `json:"metrics"`
}

// Evaluate 依据台账数据评估每个指标的覆盖情况。
// 纯函数：不修改 registry，也不写文件，便于测试与重复执行。
func Evaluate(registry *domain.Registry) Report {
	report := Report{}

	for _, metric := range registry.Metrics {
		report.Metrics = append(report.Metrics, evaluateMetric(registry, metric))
	}
	return report
}

func evaluateMetric(registry *domain.Registry, metric domain.Metric) MetricAssessment {
	assessment := MetricAssessment{
		Metric:       metric,
		ActiveRefs:   []domain.EvidenceRef{},
		ExcludedRefs: []ExcludedEvidence{},
		Claims:       []ClaimAssessment{},
	}

	classifyEvidence(registry, metric, &assessment)
	assessClaims(registry, metric, &assessment)
	resolveStatus(registry, &assessment)

	return assessment
}

func classifyEvidence(registry *domain.Registry, metric domain.Metric, assessment *MetricAssessment) {
	for _, ref := range registry.EvidenceForMetric(metric.ID) {
		if ref.SectionRelation == "" {
			assessment.ExcludedRefs = append(assessment.ExcludedRefs, ExcludedEvidence{
				Ref: ref, Code: ExcludeRelationMissing,
				Detail: "证据引用未说明与指标/章节的关系",
			})
			continue
		}
		if ref.ClaimID != "" {
			if _, ok := registry.Claim(ref.ClaimID); !ok {
				assessment.ExcludedRefs = append(assessment.ExcludedRefs, ExcludedEvidence{
					Ref: ref, Code: ExcludeClaimMissing,
					Detail: fmt.Sprintf("主张 %s 不存在", ref.ClaimID),
				})
				continue
			}
		}
		switch ref.Kind {
		case domain.EvidenceSection:
			if _, ok := registry.Section(ref.SectionID); !ok {
				assessment.ExcludedRefs = append(assessment.ExcludedRefs, ExcludedEvidence{
					Ref: ref, Code: ExcludeSectionMissing,
					Detail: fmt.Sprintf("章节 %s 不存在，不能仅凭摘要表述算作有证据", ref.SectionID),
				})
				continue
			}
		case domain.EvidenceAttachment:
			attachment, ok := registry.Attachment(ref.AttachmentID)
			if !ok {
				assessment.ExcludedRefs = append(assessment.ExcludedRefs, ExcludedEvidence{
					Ref: ref, Code: ExcludeAttachmentMiss,
					Detail: fmt.Sprintf("附件 %s 不存在", ref.AttachmentID),
				})
				continue
			}
			current, ok := attachment.Current()
			if !ok {
				assessment.ExcludedRefs = append(assessment.ExcludedRefs, ExcludedEvidence{
					Ref: ref, Code: ExcludeVersionSuperseded,
					Detail: fmt.Sprintf("附件 %s 无当前版本", ref.AttachmentID),
				})
				continue
			}
			if current.Version != ref.Version {
				assessment.ExcludedRefs = append(assessment.ExcludedRefs, ExcludedEvidence{
					Ref: ref, Code: ExcludeVersionSuperseded,
					Detail: fmt.Sprintf("附件 %s 已替换为版本 %s，旧引用 %s 保留但不计入覆盖",
						ref.AttachmentID, current.Version, ref.Version),
				})
				continue
			}
		default:
			assessment.ExcludedRefs = append(assessment.ExcludedRefs, ExcludedEvidence{
				Ref: ref, Code: ExcludeSummaryOnly,
				Detail: "未知证据类型，按无具体章节/附件处理",
			})
			continue
		}
		assessment.ActiveRefs = append(assessment.ActiveRefs, ref)
	}

	sort.SliceStable(assessment.ActiveRefs, func(i, j int) bool {
		return assessment.ActiveRefs[i].ID < assessment.ActiveRefs[j].ID
	})
}

func assessClaims(registry *domain.Registry, metric domain.Metric, assessment *MetricAssessment) {
	activeByClaim := map[string][]domain.EvidenceRef{}
	for _, ref := range assessment.ActiveRefs {
		if ref.ClaimID != "" {
			activeByClaim[ref.ClaimID] = append(activeByClaim[ref.ClaimID], ref)
		}
	}

	for _, claim := range registry.Claims {
		if claim.MetricID != metric.ID {
			continue
		}
		result := ClaimAssessment{Claim: claim, ActiveRefs: []domain.EvidenceRef{}}
		refs := activeByClaim[claim.ID]
		result.ActiveRefs = append(result.ActiveRefs, refs...)
		switch {
		case len(refs) > 0:
			result.Substantiated = true
		case claim.InSummary:
			result.Substantiated = false
			result.Reasons = append(result.Reasons, "主张仅出现在摘要中，缺少具体章节或附件，不能算作有证据")
		default:
			result.Substantiated = false
			result.Reasons = append(result.Reasons, "未找到支撑该主张的具体章节或附件")
		}
		assessment.Claims = append(assessment.Claims, result)
	}
}

func resolveStatus(registry *domain.Registry, assessment *MetricAssessment) {
	allClaimsSubstantiated := true
	for _, claimResult := range assessment.Claims {
		if !claimResult.Substantiated {
			allClaimsSubstantiated = false
			assessment.GapReasons = append(assessment.GapReasons,
				fmt.Sprintf("主张 %s 无有效证据：%s", claimResult.Claim.ID, joinReasons(claimResult.Reasons)))
		}
	}
	if len(assessment.ActiveRefs) == 0 {
		assessment.GapReasons = append(assessment.GapReasons, "没有任何计入覆盖的有效章节/附件证据")
	}

	covered := len(assessment.ActiveRefs) > 0 && allClaimsSubstantiated
	if !covered {
		assessment.Status = domain.MetricPending
		assessment.GapStatus = domain.GapOpen
		return
	}

	assessment.Status = domain.MetricCovered
	applySignOff(registry, assessment)
}

func applySignOff(registry *domain.Registry, assessment *MetricAssessment) {
	signOffs := registry.SignOffsForMetric(assessment.Metric.ID)
	var latest *domain.SignOff
	for index := range signOffs {
		candidate := signOffs[index]
		if candidate.Decision == "approved" && candidate.Confirmed {
			latest = &candidate
		}
	}
	if latest == nil {
		assessment.Status = domain.MetricPending
		assessment.GapStatus = domain.GapOpen
		assessment.GapReasons = append(assessment.GapReasons, "证据已满足覆盖，但负责人尚未确认，缺口保持打开")
		return
	}

	activeSet := map[string]bool{}
	for _, ref := range assessment.ActiveRefs {
		activeSet[ref.ID] = true
	}
	var staleBasis []string
	for _, basis := range latest.BasisRefs {
		if !activeSet[basis] {
			staleBasis = append(staleBasis, basis)
		}
	}
	if len(staleBasis) > 0 {
		assessment.Status = domain.MetricPending
		assessment.GapStatus = domain.GapOpen
		assessment.ReopenedReasons = append(assessment.ReopenedReasons,
			fmt.Sprintf("签核依据 %s 已失效（附件替换或章节缺失），缺口重新打开待补", joinReasons(staleBasis)))
		return
	}

	assessment.GapStatus = domain.GapClosed
	assessment.ClosedBy = latest
}

func joinReasons(reasons []string) string {
	out := ""
	for index, reason := range reasons {
		if index > 0 {
			out += "；"
		}
		out += reason
	}
	return out
}
