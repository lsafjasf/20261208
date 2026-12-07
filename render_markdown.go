package decisionchain

import (
	"fmt"
	"strings"
)

func RenderMinutesMarkdown(dataset *Dataset, report Report) string {
	var builder strings.Builder
	builder.WriteString("# 会议决定依赖链纪要\n\n")
	fmt.Fprintf(&builder, "- 生成时间：%s\n", report.GeneratedAt)
	builder.WriteString("- 数据契约：`decisionchain/v1`；发言、候选、决定、证据、行动、链接、调整和撤销均来自 JSON 文件。\n")
	builder.WriteString("- 组织方式：按决定依赖链聚合，不按发言顺序代替因果关系；未明确确认的讨论不升级为决定。\n\n")

	writeOverlapMarkdown(&builder, report.Overlaps)
	builder.WriteString("## 决定链\n\n")
	for _, chain := range report.Chains {
		writeChainMarkdown(&builder, chain)
	}
	writeAdjustmentMarkdown(&builder, dataset.Adjustments)
	writeContextUtterancesMarkdown(&builder, dataset, report)
	writeIntegrityMarkdown(&builder, report)
	return builder.String()
}

func writeOverlapMarkdown(builder *strings.Builder, overlaps []Overlap) {
	builder.WriteString("## 重叠发言保留\n\n")
	if len(overlaps) == 0 {
		builder.WriteString("未检测到时间区间重叠。\n\n")
		return
	}
	builder.WriteString("| 会议 | 发言 A | 发言 B | 重叠区间 | 秒数 | 处理 |\n")
	builder.WriteString("| --- | --- | --- | --- | ---: | --- |\n")
	for _, overlap := range overlaps {
		fmt.Fprintf(builder, "| %s | `%s`（%s） | `%s`（%s） | %s → %s | %d | 两条原文独立保留，不合并 |\n",
			mdCell(overlap.MeetingID), mdCell(overlap.FirstID), mdCell(overlap.SpeakerA),
			mdCell(overlap.SecondID), mdCell(overlap.SpeakerB), mdCell(overlap.OverlapStart), mdCell(overlap.OverlapEnd), overlap.OverlapSeconds)
	}
	builder.WriteString("\n本地 mock 演练由 `decisionchain mock overlap` 复现边界用例与种子重叠。\n\n")
}

func writeChainMarkdown(builder *strings.Builder, chain Chain) {
	decision := chain.Decision
	fmt.Fprintf(builder, "### `%s` %s\n\n", decision.ID, decision.Title)
	fmt.Fprintf(builder, "- 状态：`%s`；会议：%s（`%s`）\n", decision.Status, chain.MeetingTitle, decision.MeetingID)
	fmt.Fprintf(builder, "- 候选：`%s`；决定生成：%s；确认时间：%s\n", decision.CandidateID, decision.CreatedAt, decision.ConfirmedAt)
	if decision.Confirmation != nil {
		fmt.Fprintf(builder, "- 明确确认：%s @ %s；确认说明：%s\n", decision.Confirmation.Confirmer, decision.Confirmation.ConfirmedAt, mdCell(decision.Confirmation.Note))
	}
	writeRelationMarkdown(builder, "依赖决定", chain.DependsOn)
	writeRelationMarkdown(builder, "替代旧决定", chain.Replaces)
	writeRelationMarkdown(builder, "被新决定替代", chain.ReplacedBy)
	writeRelationMarkdown(builder, "下游依赖决定", chain.DependentDecisions)

	builder.WriteString("\n**确认所依据的原始发言**\n\n")
	if len(chain.SourceUtterances) == 0 {
		builder.WriteString("无。\n\n")
	} else {
		builder.WriteString("| 顺序 | 发言 ID | 发言人 | 时间 | 原文 |\n")
		builder.WriteString("| ---: | --- | --- | --- | --- |\n")
		for _, utterance := range chain.SourceUtterances {
			fmt.Fprintf(builder, "| %d | `%s` | %s | %s | %s |\n", utterance.Order, utterance.ID, mdCell(utterance.Speaker), mdCell(utterance.SpokenAt), mdCell(utterance.Text))
		}
		builder.WriteString("\n")
	}

	builder.WriteString("**批准依据证据**\n\n")
	if len(chain.Evidence) == 0 {
		builder.WriteString("无。\n\n")
	} else {
		builder.WriteString("| 证据 ID | 类型 | 标题 | 来源/引用 |\n")
		builder.WriteString("| --- | --- | --- | --- |\n")
		for _, evidence := range chain.Evidence {
			fmt.Fprintf(builder, "| `%s` | %s | %s | %s / `%s` |\n", evidence.ID, evidence.Kind, mdCell(evidence.Title), mdCell(evidence.Source), mdCell(evidence.Reference))
		}
		builder.WriteString("\n")
	}

	writeChainActionsMarkdown(builder, chain)
	if chain.Revocation != nil {
		writeRevocationMarkdown(builder, *chain.Revocation, chain.Propagation)
	}
}

func writeRelationMarkdown(builder *strings.Builder, label string, refs []DecisionRef) {
	if len(refs) == 0 {
		return
	}
	parts := make([]string, 0, len(refs))
	for _, ref := range refs {
		parts = append(parts, fmt.Sprintf("`%s` %s（`%s`）", ref.ID, mdCell(ref.Title), ref.Status))
	}
	fmt.Fprintf(builder, "- %s：%s\n", label, strings.Join(parts, "；"))
}

func mdCell(value string) string {
	value = strings.ReplaceAll(value, "|", "\\|")
	value = strings.ReplaceAll(value, "\n", " ")
	return value
}
