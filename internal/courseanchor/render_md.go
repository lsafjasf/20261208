package courseanchor

import (
	"fmt"
	"sort"
	"strings"
)

func RenderMarkdown(course Course, set CandidateSet, report AnchorReport, reviews []Review) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", course.Title)
	fmt.Fprintf(&b, "- 课程 ID：`%s`\n", course.CourseID)
	fmt.Fprintf(&b, "- 原文锁算法：`%s`\n", course.LockAlgorithm)
	fmt.Fprintf(&b, "- 原文锁 SHA-256：`%s`\n", course.LockSHA256)
	fmt.Fprintf(&b, "- 来源修订：%s\n", course.SourceRevision)
	fmt.Fprintf(&b, "- 机器语义判定：`%s`；无法证明等价时回退：`%s`\n", SemanticStatus, FallbackReview)
	fmt.Fprintf(&b, "- 锚点一致性：`%t`；所有通过候选仍需逐段人工校对\n\n", report.AllPassed)

	b.WriteString("## 跨阅读级别统一术语解释\n\n")
	b.WriteString("| 术语 | 各级别共用解释 | 原始锚点 |\n| --- | --- | --- |\n")
	terms := cloneTerms(course.Terms)
	sort.Slice(terms, func(i, j int) bool { return terms[i].Surface < terms[j].Surface })
	for _, term := range terms {
		fmt.Fprintf(&b, "| `%s` | %s | `%s` |\n", term.Surface, mdCell(term.CanonicalDefinition), term.AnchorID)
	}

	for _, candidate := range set.Candidates {
		candidateReport, _ := CandidateReportFor(report.Reports, candidate.ID)
		fmt.Fprintf(&b, "\n## 改写候选：%s（%s）\n\n", candidate.ReadingLevel.Label, candidate.ID)
		fmt.Fprintf(&b, "- 难度说明：%s\n", candidate.ReadingLevel.Description)
		fmt.Fprintf(&b, "- Mock 生成器：`%s`，seed=`%d`\n", candidate.Generator, candidate.Seed)
		fmt.Fprintf(&b, "- 术语指纹：`%s`\n", candidate.GlossaryFingerprint)
		fmt.Fprintf(&b, "- 锚点一致性：`%t`；逐段人工校对为强制闸门\n", candidateReport.Passed)

		segments := orderedSegments(course.Segments)
		for _, segment := range segments {
			mapping, _ := mappingFor(candidate, segment.ID)
			fmt.Fprintf(&b, "\n### %d. %s `%s`\n\n", segment.Order, segment.Title, segment.ID)
			b.WriteString("| 原版（锁定片段） | 改写版（" + candidate.ReadingLevel.Label + "） |\n")
			b.WriteString("| --- | --- |\n")
			fmt.Fprintf(&b, "| %s | %s |\n\n", mdCell(segment.Text), mdCell(mapping.Text))
			b.WriteString("原始锚点与保留事实：\n\n")
			writeMarkdownChecks(&b, course, candidateReport, segment, mapping)
		}
	}

	b.WriteString("\n## 审核决定与保存版本\n\n")
	b.WriteString("| 评审 | 候选 | 审核人 | 决定状态 | 阻断段落 | 版本 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	for _, review := range reviews {
		version := "—"
		if review.VersionID != nil {
			version = *review.VersionID
		}
		blocking := "无"
		if len(review.BlockingSegmentIDs) > 0 {
			blocking = strings.Join(review.BlockingSegmentIDs, ", ")
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | %s | `%s` | %s | `%s` |\n",
			review.ID, review.CandidateID, mdCell(review.Reviewer), review.Status, blocking, version)
	}
	b.WriteString("\n由 courseanchor 使用 Go 1.24 标准库生成；证据文件包括 course.json、candidates.json、anchor-report.json、reviews.json 与 versions/*.json。\n")
	return b.String()
}

func writeMarkdownChecks(b *strings.Builder, course Course, report CandidateReport, segment Segment, mapping Mapping) {
	anchorChecks := make(map[string]AnchorCheck)
	segmentCheck, _ := segmentCheckFor(report.SegmentChecks, segment.ID)
	for _, check := range segmentCheck.AnchorChecks {
		anchorChecks[check.AnchorID] = check
	}
	anchorByID := make(map[string]Anchor, len(course.Anchors))
	for _, anchor := range course.Anchors {
		anchorByID[anchor.ID] = anchor
	}
	for _, anchorID := range segment.AnchorIDs {
		anchor := anchorByID[anchorID]
		status := "FAIL"
		if anchorChecks[anchorID].Passed {
			status = "OK"
		}
		value := anchor.Value
		if anchor.Kind == "citation" {
			value = anchor.Marker
		}
		fmt.Fprintf(b, "- [%s] %s (`%s`) · %s\n", status, value, anchorID, anchor.Label)
	}
	for _, termID := range segment.TermIDs {
		term, _ := FindTerm(course.Terms, termID)
		fmt.Fprintf(b, "- 统一术语：`%s`\n", term.Surface)
	}
	if len(segmentCheck.MissingNumberTokens) > 0 || len(segmentCheck.UnexpectedNumberTokens) > 0 ||
		len(segmentCheck.MissingCitationMarkers) > 0 || len(segmentCheck.UnexpectedCitationMarkers) > 0 {
		fmt.Fprintf(b, "- 数字/引用集合检查：缺失数字 %v；多余数字 %v；缺失引用 %v；多余引用 %v\n",
			segmentCheck.MissingNumberTokens, segmentCheck.UnexpectedNumberTokens,
			segmentCheck.MissingCitationMarkers, segmentCheck.UnexpectedCitationMarkers)
	}
	if !mapping.TextMatchesSource(segment.Text) {
		b.WriteString("- 文本已改写，语义等价必须由人工逐段确认\n")
	}
}

func (m Mapping) TextMatchesSource(source string) bool {
	return m.Text == source
}

func orderedSegments(segments []Segment) []Segment {
	out := make([]Segment, len(segments))
	copy(out, segments)
	sort.Slice(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	return out
}

func mappingFor(candidate Candidate, segmentID string) (Mapping, bool) {
	for _, mapping := range candidate.Mappings {
		if mapping.SourceSegmentID == segmentID {
			return mapping, true
		}
	}
	return Mapping{}, false
}

func segmentCheckFor(checks []SegmentCheck, segmentID string) (SegmentCheck, bool) {
	for _, check := range checks {
		if check.SourceSegmentID == segmentID {
			return check, true
		}
	}
	return SegmentCheck{}, false
}

func mdCell(text string) string {
	text = strings.ReplaceAll(text, "|", `\|`)
	text = strings.ReplaceAll(text, "\n", " ")
	return text
}
