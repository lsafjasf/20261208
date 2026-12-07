package decisionchain

import (
	"fmt"
	"sort"
	"strings"
)

func writeChainActionsMarkdown(builder *strings.Builder, chain Chain) {
	builder.WriteString("**行动负责人、截止时间与依据**\n\n")
	if len(chain.Actions) == 0 {
		builder.WriteString("该决定链没有直接登记行动。\n\n")
		return
	}
	dispositions := map[string]ActionDisposition{}
	if chain.Propagation != nil {
		for _, disposition := range chain.Propagation.ActionDispositions {
			dispositions[disposition.ActionID] = disposition
		}
	}
	builder.WriteString("| 行动 | 负责人 | 截止时间 | 状态传播 | 截止依据与证据 |\n")
	builder.WriteString("| --- | --- | --- | --- | --- |\n")
	for _, item := range chain.Actions {
		action := item.Action
		effective := action.Status
		if disposition, ok := dispositions[action.ID]; ok {
			effective = disposition.EffectiveStatus
		}
		basis := mdCell(action.DueBasis)
		evidenceIDs := item.DeadlineEvidenceIDs
		if len(evidenceIDs) == 0 {
			evidenceIDs = action.DueBasisEvidenceIDs
		}
		if len(evidenceIDs) > 0 {
			basis += "；证据=" + strings.Join(quoteIDs(evidenceIDs), ", ")
		}
		basis += "；授权链=" + strings.Join(quoteIDs(item.ViaDecisionIDs), ", ")
		actionCell := fmt.Sprintf("`%s`<br>%s", action.ID, mdCell(action.Title))
		statusCell := fmt.Sprintf("`%s` → `%s`", action.Status, effective)
		fmt.Fprintf(builder, "| %s | %s | %s | %s | %s |\n", actionCell, mdCell(action.Owner), mdCell(action.DueAt), statusCell, basis)
	}
	builder.WriteString("\n")
}

func writeRevocationMarkdown(builder *strings.Builder, revocation Revocation, propagation *RevocationImpact) {
	builder.WriteString("**撤销记录与原链保留**\n\n")
	fmt.Fprintf(builder, "- 撤销记录：`%s`；撤销时间：%s；操作人：%s\n", revocation.ID, revocation.RevokedAt, revocation.Actor)
	fmt.Fprintf(builder, "- 撤销原因：%s\n", mdCell(revocation.Reason))
	fmt.Fprintf(builder, "- 批准/依据：%s（证据 %s）\n", mdCell(revocation.Basis), strings.Join(quoteIDs(revocation.BasisEvidenceIDs), ", "))
	if revocation.ReplacedBy != "" {
		fmt.Fprintf(builder, "- 替代决定：`%s`；旧决定节点、旧边、旧行动和证据均保留。\n", revocation.ReplacedBy)
	}
	fmt.Fprintf(builder, "- 受影响决定：%s\n", strings.Join(quoteIDs(revocation.AffectedDecisionIDs), ", "))
	fmt.Fprintf(builder, "- 依据失效决定：%s\n", strings.Join(quoteIDs(revocation.BasisLostDecisionIDs), ", "))
	fmt.Fprintf(builder, "- 停止行动：%s\n", strings.Join(quoteIDs(revocation.StoppedActionIDs), ", "))
	fmt.Fprintf(builder, "- 转人工复核：%s\n", strings.Join(quoteIDs(revocation.ReviewActionIDs), ", "))
	fmt.Fprintf(builder, "- 已完成但陈旧：%s（完成历史不删除，标记 `stale_completed`）\n", strings.Join(quoteIDs(revocation.StaleCompletedActionIDs), ", "))
	if propagation != nil && len(propagation.ActionDispositions) > 0 {
		builder.WriteString("\n| 行动 | 传播处置 | 原因 |\n| --- | --- | --- |\n")
		for _, disposition := range propagation.ActionDispositions {
			fmt.Fprintf(builder, "| `%s` | `%s` / `%s` | %s |\n", disposition.ActionID, disposition.EffectiveStatus, disposition.Disposition, mdCell(disposition.Reason))
		}
	}
	builder.WriteString("\n")
}

func writeAdjustmentMarkdown(builder *strings.Builder, adjustments []Adjustment) {
	builder.WriteString("## 人工调整审计\n\n")
	if len(adjustments) == 0 {
		builder.WriteString("没有人工调整记录。\n\n")
		return
	}
	builder.WriteString("| 调整 ID | 时间/操作人 | 对象 | 字段 | 旧值 → 新值 | 依据 |\n")
	builder.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	for _, adjustment := range adjustments {
		object := fmt.Sprintf("%s:`%s`", adjustment.EntityType, adjustment.EntityID)
		change := fmt.Sprintf("%s → %s", mdCell(adjustment.OldValue), mdCell(adjustment.NewValue))
		fmt.Fprintf(builder, "| `%s` | %s / %s | %s | `%s` | %s | %s |\n",
			adjustment.ID, adjustment.At, mdCell(adjustment.Actor), object, adjustment.Field, change, mdCell(adjustment.Basis))
	}
	builder.WriteString("\n人工调整只追加调整记录、变更事件和必要的新连接；原始值与旧链仍可追溯。\n\n")
}

func writeContextUtterancesMarkdown(builder *strings.Builder, dataset *Dataset, report Report) {
	chainSources := map[string]struct{}{}
	for _, chain := range report.Chains {
		for _, utterance := range chain.SourceUtterances {
			chainSources[utterance.ID] = struct{}{}
		}
	}
	adjustmentBasis := ""
	for _, adjustment := range dataset.Adjustments {
		adjustmentBasis += adjustment.Basis + "\n"
	}
	meetings := append([]Meeting{}, dataset.Meetings...)
	sort.SliceStable(meetings, func(i, j int) bool {
		if meetings[i].Sequence != meetings[j].Sequence {
			return meetings[i].Sequence < meetings[j].Sequence
		}
		return meetings[i].ID < meetings[j].ID
	})
	builder.WriteString("## 未直接成为决定来源的发言\n\n")
	builder.WriteString("以下发言按会议和顺序原样保留，包括开场、重叠演练、流程说明和人工调整依据；它们不会仅凭发言内容升级为决定。\n\n")
	hasContext := false
	for _, meeting := range meetings {
		utterances := append([]Utterance{}, meeting.Utterances...)
		sort.SliceStable(utterances, func(i, j int) bool {
			if utterances[i].Order != utterances[j].Order {
				return utterances[i].Order < utterances[j].Order
			}
			return utterances[i].ID < utterances[j].ID
		})
		for _, utterance := range utterances {
			if _, inChain := chainSources[utterance.ID]; inChain {
				continue
			}
			hasContext = true
			tags := []string{}
			if len(utterance.OverlapOf) > 0 {
				tags = append(tags, "重叠保留")
			}
			if strings.Contains(adjustmentBasis, utterance.ID) {
				tags = append(tags, "人工调整依据")
			}
			if len(utterance.Tags) > 0 {
				tags = append(tags, utterance.Tags...)
			}
			tagText := ""
			if len(tags) > 0 {
				tagText = " `[" + strings.Join(tags, ", ") + "]`"
			}
			fmt.Fprintf(builder, "- %s / 顺序 %d / %s / `%s`%s：%s\n", meeting.ID, utterance.Order, mdCell(utterance.Speaker), utterance.ID, tagText, mdCell(utterance.Text))
		}
	}
	if !hasContext {
		builder.WriteString("无。\n")
	}
	builder.WriteString("\n")
}

func writeIntegrityMarkdown(builder *strings.Builder, report Report) {
	builder.WriteString("## 完整性校验\n\n")
	if len(report.IntegrityIssues) == 0 {
		builder.WriteString("JSON 引用、明确确认、批准证据连接、重叠检测和撤销传播重算均通过。\n")
		return
	}
	for _, issue := range report.IntegrityIssues {
		fmt.Fprintf(builder, "- [%s/%s] %s\n", issue.Code, issue.Severity, issue.Message)
	}
}

func quoteIDs(ids []string) []string {
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != "" {
			result = append(result, "`"+id+"`")
		}
	}
	return result
}
