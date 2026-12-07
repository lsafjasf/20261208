package coursecover

import (
	"fmt"
	"strings"
)

func statusLabel(s string) string {
	switch s {
	case StatusCovered:
		return "已覆盖(证据齐全)"
	case StatusNeedsEvidence:
		return "匹配但缺证据"
	case StatusGap:
		return "缺口(无逐项匹配)"
	case StatusExempted:
		return "教师豁免(原始缺口仍保留)"
	default:
		return s
	}
}

// RenderMatrixText renders the coverage matrix plus the three diff lists.
func RenderMatrixText(r *Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "课程 %s %s — 覆盖矩阵（匹配规则：%s）\n", r.CourseID, r.CourseTitle, r.Matching)
	fmt.Fprintf(&b, "生成时间 %s\n", r.GeneratedAt)
	b.WriteString(strings.Repeat("=", 72) + "\n")

	b.WriteString("\n[目标矩阵]\n")
	for _, row := range r.Objectives {
		fmt.Fprintf(&b, "● %s  %s\n", row.Objective.String(), row.Title)
		fmt.Fprintf(&b, "    原始状态: %s → 生效状态: %s\n", statusLabel(row.RawStatus), statusLabel(row.EffectiveStatus))
		if row.Reason != "" {
			fmt.Fprintf(&b, "    判定: %s\n", row.Reason)
		}
		if len(row.ReferenceVersions) > 0 {
			fmt.Fprintf(&b, "    活动引用到的版本: %s\n", strings.Join(row.ReferenceVersions, ", "))
		}
		for _, ac := range row.ExactActivities {
			ev := "无证据"
			if ac.HasEvidence {
				ev = fmt.Sprintf("%d 条证据 / 评估 %s", ac.EvidenceCount, strings.Join(ac.AssessmentIDs, ","))
			}
			fmt.Fprintf(&b, "    - 逐项匹配活动 %s@%s 《%s》[%s] %s\n", ac.ActivityID, ac.ActivityVersion, ac.Title, ac.Status, ev)
		}
		for _, ri := range row.StaleRefs {
			fmt.Fprintf(&b, "    ! 旧版本引用 %s@%s → %s（%s）\n", ri.ActivityID, ri.ActivityVersion, ri.Ref.String(), "版本不一致")
		}
		if len(row.ExemptionIDs) > 0 {
			fmt.Fprintf(&b, "    豁免记录: %s（不抹除上述缺口）\n", strings.Join(row.ExemptionIDs, ", "))
		}
		if len(row.CandidateIDs) > 0 {
			fmt.Fprintf(&b, "    Mock 候选: %s\n", strings.Join(row.CandidateIDs, ", "))
		}
	}

	renderIssueSections(&b, r)
	renderGate(&b, r.Gate)
	fmt.Fprintf(&b, "\n汇总: 目标 %d | 真实覆盖 %d | 缺证据 %d | 缺口 %d | 豁免生效 %d | 缺失 %d 多余 %d 冲突 %d | 门禁阻断项 %d\n",
		r.Summary.Objectives, r.Summary.RawCovered, r.Summary.NeedsEvidence, r.Summary.Gap,
		r.Summary.Exempted, r.Summary.MissingCount, r.Summary.ExtraCount, r.Summary.ConflictCount, r.Summary.Blocking)
	return b.String()
}

// RenderIssuesText renders only the missing/extra/conflict lists.
func RenderIssuesText(r *Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "差异清单（%s）\n", r.Matching)
	renderIssueSections(&b, r)
	renderGate(&b, r.Gate)
	return b.String()
}

func renderIssueSections(b *strings.Builder, r *Report) {
	b.WriteString("\n[缺失 missing] 当前目标没有“标识@版本”逐项匹配且带证据的覆盖\n")
	if len(r.Missing) == 0 {
		b.WriteString("  （无）\n")
	}
	for _, m := range r.Missing {
		fmt.Fprintf(b, "  - %s 《%s》 [%s/%s]\n", m.Objective.String(), m.Title, m.Kind, m.Cause)
		fmt.Fprintf(b, "      %s\n", m.Reason)
		if len(m.Activities) > 0 {
			fmt.Fprintf(b, "      相关活动: %s\n", strings.Join(m.Activities, ", "))
		}
		if len(m.CandidateIDs) > 0 {
			fmt.Fprintf(b, "      可采纳候选: %s\n", strings.Join(m.CandidateIDs, ", "))
		}
		if m.ExemptionID != "" {
			fmt.Fprintf(b, "      已标记豁免: %s（缺口仍计入本清单）\n", m.ExemptionID)
		}
	}

	b.WriteString("\n[多余 extra] 活动引用了当前注册表中不存在的目标标识\n")
	if len(r.Extra) == 0 {
		b.WriteString("  （无）\n")
	}
	for _, e := range r.Extra {
		fmt.Fprintf(b, "  - %s@%s 引用 %s\n", e.ActivityID, e.ActivityVersion, e.Ref.String())
		fmt.Fprintf(b, "      %s\n", e.Reason)
	}

	b.WriteString("\n[冲突 conflict] 同一目标标识存在版本不一致的活动引用\n")
	if len(r.Conflicts) == 0 {
		b.WriteString("  （无）\n")
	}
	for _, c := range r.Conflicts {
		split := ""
		if c.Split {
			split = fmt.Sprintf("；同标识还并存版本 %s", strings.Join(c.OtherVersions, ", "))
		}
		fmt.Fprintf(b, "  - %s@%s 引用 %s，当前为 %s%s\n", c.ActivityID, c.ActivityVersion, c.Ref.String(), c.Current.String(), split)
		fmt.Fprintf(b, "      %s\n", c.Reason)
		if c.ExemptionID != "" {
			fmt.Fprintf(b, "      已被豁免记录 %s 确认（冲突项保留）\n", c.ExemptionID)
		}
	}

	if len(r.Retired) > 0 {
		fmt.Fprintf(b, "\n[已退役活动] %s（其引用不再计入活跃差异，退役依据见 revisions.json）\n", strings.Join(r.Retired, ", "))
	}
}

func renderGate(b *strings.Builder, g GateResult) {
	b.WriteString("\n[门禁 verify]\n")
	if g.OK {
		b.WriteString("  PASS：所有目标均有证据覆盖或有效豁免，且无未处理的多余/冲突引用。\n")
		return
	}
	b.WriteString("  BLOCKED：以下项目阻止自动通过（豁免只记录认定，不删除缺口）：\n")
	for _, x := range g.CoverageBlockers {
		fmt.Fprintf(b, "    - 覆盖缺口未豁免: %s\n", x)
	}
	for _, x := range g.OrphanRefs {
		fmt.Fprintf(b, "    - 多余引用待改指/退役: %s\n", x)
	}
	for _, x := range g.UnacknowledgedConflicts {
		fmt.Fprintf(b, "    - 版本冲突未被豁免确认: %s\n", x)
	}
	if len(g.AcknowledgedExemptions) > 0 {
		fmt.Fprintf(b, "  已生效豁免: %s\n", strings.Join(g.AcknowledgedExemptions, ", "))
	}
}

// RenderCompareText contrasts the legacy id-only matrix with strict matching.
func RenderCompareText(c *CompareReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "匹配规则对比：旧的“仅按目标 ID” vs 严格“ID@版本逐项匹配”\n")
	b.WriteString(strings.Repeat("=", 72) + "\n")
	naiveCovered := 0
	for _, row := range c.Rows {
		if row.NaiveRawStatus == StatusCovered {
			naiveCovered++
		}
		flag := "  "
		if row.FalseComplete {
			flag = "✗ "
		} else if row.Diverges {
			flag = "~ "
		} else {
			flag = "✓ "
		}
		fmt.Fprintf(&b, "%s%s 《%s》\n", flag, row.Objective.String(), row.Title)
		fmt.Fprintf(&b, "    id-only : %s（活动 %s）\n", statusLabel(row.NaiveRawStatus), strings.Join(row.NaiveActivities, ","))
		fmt.Fprintf(&b, "    strict  : %s（活动 %s）\n", statusLabel(row.StrictRawStatus), strings.Join(row.StrictActivities, ","))
		if row.FalseComplete || row.Diverges {
			fmt.Fprintf(&b, "    → %s\n", row.Explanation)
		}
	}
	fmt.Fprintf(&b, "\n虚假完整目标数: %d（id-only 下 %d/%d 显示覆盖）\n", c.FalseCompleteCount, naiveCovered, len(c.Rows))
	return b.String()
}

// RenderImpactText renders the shared-activity fan-out analysis.
func RenderImpactText(in *ImpactReport) string {
	var b strings.Builder
	a := in.Activity
	fmt.Fprintf(&b, "活动影响分析: %s@%s 《%s》\n", a.ID, a.Version, a.Title)
	if in.Shared {
		fmt.Fprintf(&b, "该活动被 %d 个目标共同引用 —— 修改任一引用前必须逐项检查全部共同目标与评估证据。\n", in.ReferenceCount)
	} else {
		fmt.Fprintf(&b, "该活动引用 %d 个目标。\n", in.ReferenceCount)
	}
	fmt.Fprintf(&b, "评估证据: %d 份评估 %s，共 %d 条证据，有证据=%v\n",
		len(in.AssessmentIDs), strings.Join(in.AssessmentIDs, ","), in.EvidenceCount, in.HasEvidence)
	b.WriteString(strings.Repeat("-", 72) + "\n")
	for _, ri := range in.RefImpacts {
		fmt.Fprintf(&b, "引用 %s → 状态 %s\n", ri.Ref.String(), impactStateLabel(ri.State))
		if ri.Current != nil {
			fmt.Fprintf(&b, "    当前目标: %s 《%s》；矩阵生效状态: %s\n", ri.Current.String(), ri.ObjectiveTitle, ri.ObjectiveStatus)
		}
		fmt.Fprintf(&b, "    共享证据: 评估 %s / %d 条（%v）\n", strings.Join(ri.AssessmentIDs, ","), ri.EvidenceCount, ri.HasEvidence)
		if ri.ChangePreview != nil {
			p := ri.ChangePreview
			verdict := "未解决"
			if p.Fixed {
				verdict = "修复"
			} else if p.Breaks {
				verdict = "产生新问题"
			}
			fmt.Fprintf(&b, "    修改预览: %s → %s（%s）\n", p.From.String(), p.To.String(), verdict)
			fmt.Fprintf(&b, "      %s\n", p.Note)
		}
	}
	if len(in.CrossCheck) > 0 {
		b.WriteString("\n[联动检查]\n")
		for _, c := range in.CrossCheck {
			fmt.Fprintf(&b, "  - %s\n", c)
		}
	}
	return b.String()
}

func impactStateLabel(s string) string {
	switch s {
	case "exact":
		return "逐项匹配"
	case "version-mismatch":
		return "标识相同但版本冲突"
	case "unknown-objective":
		return "目标标识不存在（多余引用）"
	default:
		return s
	}
}
