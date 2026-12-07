package main

import (
	"fmt"

	"difcheck/internal/analyze"
)

var statusText = map[string]string{
	analyze.StatusOK:           "未发现差异证据",
	analyze.StatusSuspicious:   "可疑，等待教师说明",
	analyze.StatusReviewed:     "已有教师说明闭环",
	analyze.StatusInconclusive: "样本不足，无法定论",
	analyze.StatusSuperseded:   "旧版本（历史保留）",
}

func printSummary(r analyze.Report) {
	fmt.Printf("\n分析时间 %s，参照群体 %s，门槛 n>=%d alpha=%.2f 效应量>=%.2f\n",
		r.GeneratedAt, r.ReferenceGroupID, r.Thresholds.MinGroupSample,
		r.Thresholds.Alpha, r.Thresholds.MinEffectSize)
	fmt.Println("------------------------------------------------------------")
	for _, ir := range r.Items {
		fmt.Printf("题目 %s@%s  结论: %s\n", ir.ItemID, ir.ItemVersion, statusText[ir.Status])
		for _, g := range ir.Groups {
			mark := "OK"
			if !g.MeetsThreshold {
				mark = "样本不足"
			}
			fmt.Printf("  %-6s %-18s n=%-4d 正确率=%.2f  分布=%s [%s]\n",
				g.GroupID, g.Label, g.N, g.CorrectRate, formatDist(g.Distribution), mark)
		}
		for _, c := range ir.Comparisons {
			if c.MeetsThreshold {
				flag := "  "
				if c.Flagged {
					flag = "⚠ "
				}
				fmt.Printf("  %s对比 %s->%s: gap=%+.2f z=%+.2f p=%.4f 卡方p=%.4f 归因=%s\n",
					flag, c.ReferenceID, c.GroupID, c.RateGap, c.Z, c.PValue,
					c.Chi2PValue, c.SuspectedCause)
			} else {
				fmt.Printf("    对比 ->%s: %s\n", c.GroupID, c.Reason)
			}
		}
		if ir.TeacherNote != nil {
			fmt.Printf("  教师说明[%s]: %s\n", ir.TeacherNote.Conclusion, ir.TeacherNote.Note)
		}
		fmt.Println()
	}
	fmt.Println("完整结果（含各版本历史运行记录）: output/report.json")
}

func formatDist(ds []analyze.Distribution) string {
	s := ""
	for i, d := range ds {
		if i > 0 {
			s += " "
		}
		s += fmt.Sprintf("%s:%.0f%%", d.Option, d.Share*100)
	}
	return s
}
