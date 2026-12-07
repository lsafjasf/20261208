package decisionchain

import (
	"fmt"
	"strings"
)

func RenderValidationText(report *ValidationReport) string {
	var builder strings.Builder
	status := "通过"
	if !report.OK {
		status = "未通过"
	}
	fmt.Fprintf(&builder, "决策链校验：%s（生成于 %s）\n", status, report.GeneratedAt)
	fmt.Fprintf(&builder, "错误=%d 警告=%d 问题总数=%d\n", report.ErrorCount, report.WarningCount, report.IssueCount)
	c := report.Counts
	fmt.Fprintf(&builder, "计数：会议=%d 发言=%d 候选=%d 决定=%d 证据=%d 行动=%d 连接=%d 人工调整=%d 撤销=%d 变更=%d 重叠=%d\n",
		c.Meetings, c.Utterances, c.Candidates, c.Decisions, c.Evidence, c.Actions, c.Links, c.Adjustments, c.Revocations, c.Changes, c.Overlaps)
	for _, overlap := range report.Overlaps {
		fmt.Fprintf(&builder, "重叠：%s %s↔%s %s 至 %s（%d 秒，两条记录均保留）\n",
			overlap.MeetingID, overlap.FirstID, overlap.SecondID, overlap.OverlapStart, overlap.OverlapEnd, overlap.OverlapSeconds)
	}
	if len(report.Issues) == 0 {
		builder.WriteString("未发现引用、确认、证据连接或撤销传播问题。\n")
	} else {
		for _, issue := range report.Issues {
			fmt.Fprintf(&builder, "- [%s/%s] %s\n", issue.Code, issue.Severity, issue.Message)
		}
	}
	for _, check := range report.RevocationChecks {
		state := "一致"
		if !check.OK {
			state = "不一致"
		}
		fmt.Fprintf(&builder, "撤销链 %s → %s：%s；停止=%s；复核=%s；陈旧完成=%s\n",
			check.RevocationID, check.DecisionID, state,
			formatStringList(check.Impact.StoppedActionIDs),
			formatStringList(check.Impact.ReviewActionIDs),
			formatStringList(check.Impact.StaleCompletedActionIDs))
	}
	return builder.String()
}

func RenderReportText(report Report) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "决策依赖链报告（%s）\n", report.GeneratedAt)
	c := report.Counts
	fmt.Fprintf(&builder, "决定=%d 行动=%d 证据=%d 连接=%d 重叠=%d 撤销=%d\n\n",
		c.Decisions, c.Actions, c.Evidence, c.Links, c.Overlaps, c.Revocations)
	for _, chain := range report.Chains {
		decision := chain.Decision
		fmt.Fprintf(&builder, "%s [%s] %s\n", decision.ID, decision.Status, decision.Title)
		if chain.MeetingTitle != "" {
			fmt.Fprintf(&builder, "会议：%s（%s）\n", chain.MeetingTitle, decision.MeetingID)
		}
		if decision.Confirmation != nil {
			fmt.Fprintf(&builder, "确认：%s @ %s；批准证据=%s\n", decision.Confirmation.Confirmer, decision.Confirmation.ConfirmedAt, formatStringList(decision.Confirmation.ApprovalEvidenceIDs))
		}
		if len(chain.DependsOn) > 0 {
			fmt.Fprintf(&builder, "依赖决定：%s\n", formatDecisionRefs(chain.DependsOn))
		}
		if len(chain.Replaces) > 0 {
			fmt.Fprintf(&builder, "替代决定：%s\n", formatDecisionRefs(chain.Replaces))
		}
		if len(chain.ReplacedBy) > 0 {
			fmt.Fprintf(&builder, "被替代为：%s\n", formatDecisionRefs(chain.ReplacedBy))
		}
		if len(chain.DependentDecisions) > 0 {
			fmt.Fprintf(&builder, "下游依赖决定：%s\n", formatDecisionRefs(chain.DependentDecisions))
		}
		dispositions := map[string]ActionDisposition{}
		if chain.Propagation != nil {
			for _, disposition := range chain.Propagation.ActionDispositions {
				dispositions[disposition.ActionID] = disposition
			}
		}
		for _, item := range chain.Actions {
			action := item.Action
			effective := action.Status
			if disposition, ok := dispositions[action.ID]; ok {
				effective = disposition.EffectiveStatus
			}
			fmt.Fprintf(&builder, "  - 行动 %s %s\n", action.ID, action.Title)
			fmt.Fprintf(&builder, "    负责人=%s；截止=%s；当前状态=%s；传播状态=%s；经决定=%s\n",
				action.Owner, action.DueAt, action.Status, effective, formatStringList(item.ViaDecisionIDs))
			fmt.Fprintf(&builder, "    截止依据=%s\n", action.DueBasis)
		}
		if chain.Revocation != nil {
			revocation := chain.Revocation
			fmt.Fprintf(&builder, "撤销 %s @ %s：%s\n", revocation.ID, revocation.RevokedAt, revocation.Reason)
			fmt.Fprintf(&builder, "  停止=%s；复核=%s；陈旧完成=%s；原链保留\n",
				formatStringList(revocation.StoppedActionIDs),
				formatStringList(revocation.ReviewActionIDs),
				formatStringList(revocation.StaleCompletedActionIDs))
		}
		builder.WriteString("\n")
	}
	return builder.String()
}

func RenderMockText(drill OverlapDrill) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "本地重叠发言 Mock 演练（%s）\n", drill.GeneratedAt)
	fmt.Fprintf(&builder, "引擎=%s；确定性=%v；失败断言=%d\n", drill.Engine, drill.Deterministic, drill.Summary.FailedAssertions)
	fmt.Fprintf(&builder, "种子重叠=%d；内置用例=%d；检测重叠=%d；保留发言=%d\n",
		len(drill.SeedOverlaps), drill.Summary.CaseCount, drill.Summary.OverlapCount, drill.Summary.PreservedUtteranceCount)
	for _, assertion := range drill.SeedAssertions {
		fmt.Fprintf(&builder, "- 种子 [%s] %s：%s\n", markOK(assertion.OK), assertion.Code, assertion.Message)
	}
	for _, caseData := range drill.Cases {
		fmt.Fprintf(&builder, "- 用例 %s：检测重叠=%d；保留=%d；合并=%v\n",
			caseData.ID, len(caseData.DetectedOverlaps), len(caseData.PreservedUtteranceIDs), caseData.MergedIntoSingleRecord)
		for _, assertion := range caseData.Assertions {
			if !assertion.OK {
				fmt.Fprintf(&builder, "  - 失败断言 [%s] %s\n", assertion.Code, assertion.Message)
			}
		}
	}
	if drill.Summary.FailedAssertions == 0 {
		builder.WriteString("全部演练断言通过：重叠只计算交集，原始发言不合并、不自动升级决定。\n")
	}
	return builder.String()
}

func RenderImpactText(check RevocationCheck) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "撤销影响分析 %s → %s：校验=%v\n", check.RevocationID, check.DecisionID, check.OK)
	impact := check.Impact
	fmt.Fprintf(&builder, "受影响决定=%s\n", formatStringList(impact.AffectedDecisionIDs))
	fmt.Fprintf(&builder, "依据失效决定=%s\n", formatStringList(impact.BasisLostDecisionIDs))
	fmt.Fprintf(&builder, "停止行动=%s\n", formatStringList(impact.StoppedActionIDs))
	fmt.Fprintf(&builder, "转复核行动=%s\n", formatStringList(impact.ReviewActionIDs))
	fmt.Fprintf(&builder, "陈旧完成行动=%s\n", formatStringList(impact.StaleCompletedActionIDs))
	for _, disposition := range impact.ActionDispositions {
		fmt.Fprintf(&builder, "- %s [%s→%s/%s] %s\n", disposition.ActionID, disposition.CurrentStatus, disposition.EffectiveStatus, disposition.Disposition, disposition.Reason)
	}
	for _, issue := range check.Issues {
		fmt.Fprintf(&builder, "- [%s/%s] %s\n", issue.Code, issue.Severity, issue.Message)
	}
	return builder.String()
}

func formatDecisionRefs(refs []DecisionRef) string {
	values := make([]string, 0, len(refs))
	for _, ref := range refs {
		values = append(values, ref.ID+"("+ref.Status+")")
	}
	return formatStringList(values)
}

func markOK(ok bool) string {
	if ok {
		return "PASS"
	}
	return "FAIL"
}
