package render

import (
	"fmt"
	"strings"

	"summaryrank/internal/backfill"
	"summaryrank/internal/store"
	"summaryrank/internal/summary"
)

func score3(s float64) string  { return fmt.Sprintf("%.3f", s) }
func factor2(s float64) string { return fmt.Sprintf("%.2f", s) }

func signedPct(rel float64) string {
	s := fmt.Sprintf("%.1f%%", rel*100)
	if rel >= 0 {
		return "+" + s
	}
	return s
}

func metricIDsLine(ids []string) string {
	quoted := make([]string, len(ids))
	for i, id := range ids {
		quoted[i] = "`" + id + "`"
	}
	return strings.Join(quoted, "、")
}

func lockBadge(v summary.ParagraphView) string {
	if !v.Locked {
		return ""
	}
	if v.PinPosition {
		return "　**[人工锁定·位置固定]**"
	}
	return "　**[人工锁定·文案保护]**"
}

// Summary 渲染普通摘要或回刷摘要为 Markdown。
func Summary(s summary.Summary, bf *backfill.Report) string {
	var b strings.Builder
	b.WriteString("# " + s.Title + "\n\n")
	fmt.Fprintf(&b, "- 轮次：`%s`　生成时间：%s\n", s.RoundID, s.GeneratedAt)
	fmt.Fprintf(&b, "- 权重版本：`%s`（变化幅度 %.2f / 样本量 %.2f / 证据版本 %.2f）\n",
		s.ProfileID, s.Weights.Change, s.Weights.Sample, s.Weights.Evidence)
	fmt.Fprintf(&b, "- 快照指纹：`%s`\n", store.Short(s.SnapshotSha256))
	if bf != nil {
		fmt.Fprintf(&b, "- 回刷：`%s`，仅重排受影响段落（范围 %s），变更指标 %d 个，保护锁定结论 %d 条\n",
			bf.BackfillID, bf.ReorderScope, len(bf.ChangedMetricIDs), len(bf.LockedConclusionsPreserved))
	}
	b.WriteString("\n## 摘要段落（按综合优先级）\n\n")

	changeByID := map[string]backfill.ParagraphChange{}
	if bf != nil {
		for _, c := range bf.ParagraphChanges {
			changeByID[c.ParagraphID] = c
		}
	}

	for _, v := range s.Paragraphs {
		status := ""
		if bf != nil {
			if c, ok := changeByID[v.ParagraphID]; ok {
				status = "　`" + c.Status + "`"
			}
		}
		fmt.Fprintf(&b, "%d. **%s**%s%s（综合分 %s）\n\n",
			v.Rank, v.Title, lockBadge(v), status, score3(v.Score))
		fmt.Fprintf(&b, "   %s\n\n", v.Conclusion)
		fmt.Fprintf(&b, "   <sub>关联指标：%s；内容哈希 `%s`</sub>\n",
			metricIDsLine(v.MetricIDs), store.Short(v.ContentSha256))
		if v.Locked {
			fmt.Fprintf(&b, "\n   <sub>锁定依据（%s，%s）：%s</sub>\n",
				v.LockedBy, v.LockedAt, v.LockReason)
		}
		if bf != nil {
			if c, ok := changeByID[v.ParagraphID]; ok {
				fmt.Fprintf(&b, "\n   <sub>回刷说明：%s</sub>\n", c.Detail)
			}
		}
		b.WriteString("\n")
	}

	b.WriteString("## 指标排序明细\n\n")
	b.WriteString("| 名次 | 指标 | 变化幅度 | 样本量 | 证据版本 | 变化因子 | 样本因子 | 证据因子 | 综合分 | 纳入理由 |\n")
	b.WriteString("|---:|---|---:|---:|---:|---:|---:|---:|---:|---|\n")
	for _, it := range s.Ranking.Included {
		reason := ""
		if len(it.IncludeReasons) > 0 {
			reason = it.IncludeReasons[0]
		}
		fmt.Fprintf(&b, "| %d | %s（`%s`） | %s | %d | v%d/%s | %s | %s | %s | %s | %s |\n",
			it.Rank, it.Name, it.MetricID, signedPct(it.Signals.RelChange),
			it.SampleSize, it.EvidenceVersion, it.EvidenceStatus,
			factor2(it.Factors.Change), factor2(it.Factors.Sample), factor2(it.Factors.Evidence),
			score3(it.Score), reason)
	}

	b.WriteString("\n## 排除指标与理由\n\n")
	if len(s.Ranking.Excluded) == 0 {
		b.WriteString("本轮没有指标被排除。\n")
	} else {
		for _, it := range s.Ranking.Excluded {
			fmt.Fprintf(&b, "- %s（`%s`）：%s\n", it.Name, it.MetricID,
				strings.Join(it.ExcludeReasons, "；"))
		}
	}

	b.WriteString("\n---\n")
	b.WriteString("排序不是“变化越大越靠前”：变化幅度、样本量置信度、证据版本按权重共同决定名次；\n")
	b.WriteString("所有纳入与排除理由见 JSON 产物 `ranking.items`。\n")
	return b.String()
}
