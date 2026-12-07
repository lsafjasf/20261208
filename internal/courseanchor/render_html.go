package courseanchor

import (
	"fmt"
	"html"
	"strings"
)

const comparisonCSS = `
:root{--ink:#18202a;--muted:#5d6775;--line:#dbe2ea;--paper:#f5f7fa;--card:#fff;--ok:#0b7a53;--warn:#9a5a00;--bad:#a12626}
*{box-sizing:border-box}body{margin:0;background:var(--paper);color:var(--ink);font:15px/1.7 -apple-system,BlinkMacSystemFont,"Segoe UI","Noto Sans SC",sans-serif}
.wrap{max-width:1180px;margin:0 auto;padding:32px 24px 64px}
h1{font-size:30px;margin:0 0 8px}h2{font-size:22px;margin:34px 0 14px}h3{font-size:17px;margin:24px 0 10px}
.meta{color:var(--muted);font-size:13px}.mono{font-family:ui-monospace,SFMono-Regular,Menlo,monospace}
.card{background:var(--card);border:1px solid var(--line);border-radius:12px;padding:18px;margin:14px 0;box-shadow:0 1px 2px rgba(24,32,42,.04)}
.pair{display:grid;grid-template-columns:1fr 1fr;gap:14px}.panel{border:1px solid var(--line);border-radius:10px;overflow:hidden}
.panel-head{display:flex;justify-content:space-between;gap:8px;padding:9px 13px;background:#eef2f7;font-size:12px;font-weight:600;color:var(--muted)}
.body{padding:14px}.text{margin:0 0 10px}.anchors{margin:0;padding:0;list-style:none;font-size:12px;color:var(--muted)}
.anchors li{padding:4px 0;border-top:1px dashed var(--line)}.ok-text{color:var(--ok);font-weight:700}.bad-text{color:var(--bad);font-weight:700}
.badge{display:inline-block;border-radius:999px;padding:2px 9px;font-size:12px;background:#e9edf3;color:var(--muted)}
.badge.ok{background:#e3f4ec;color:var(--ok)}.badge.warn{background:#fff1d8;color:var(--warn)}.badge.bad{background:#fbe5e5;color:var(--bad)}
table{width:100%;border-collapse:collapse;background:var(--card);font-size:13px}th,td{border:1px solid var(--line);padding:9px 11px;text-align:left;vertical-align:top}
th{background:#eef2f7}.anchor-id{font-family:ui-monospace,monospace;font-size:12px;color:var(--muted)}
@media(max-width:840px){.pair{grid-template-columns:1fr}.wrap{padding:20px 12px 48px}}
`

func RenderHTML(course Course, set CandidateSet, report AnchorReport, reviews []Review) string {
	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"zh-CN\"><head><meta charset=\"utf-8\">")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">")
	fmt.Fprintf(&b, "<title>%s · courseanchor</title><style>%s</style></head><body><main class=\"wrap\">", html.EscapeString(course.Title), comparisonCSS)
	fmt.Fprintf(&b, "<h1>%s</h1>", html.EscapeString(course.Title))
	fmt.Fprintf(&b, "<div class=\"meta\">课程 <span class=\"mono\">%s</span> · 锁 <span class=\"mono\">%s</span></div>",
		html.EscapeString(course.CourseID), html.EscapeString(course.LockSHA256))
	fmt.Fprintf(&b, "<p class=\"meta\">机器语义判定 <span class=\"mono\">%s</span>，回退 <span class=\"mono\">%s</span>。数字、代码、术语与引用只接受原始锚点；任一候选通过机器锚点检查后仍必须逐段人工确认。</p>",
		html.EscapeString(SemanticStatus), html.EscapeString(FallbackReview))

	b.WriteString("<section><h2>跨阅读级别统一术语解释</h2><table><thead><tr><th>术语</th><th>各级别共用解释</th><th>原始锚点</th></tr></thead><tbody>")
	for _, term := range course.Terms {
		fmt.Fprintf(&b, "<tr><td><span class=\"mono\">%s</span></td><td>%s</td><td class=\"anchor-id\">%s</td></tr>",
			html.EscapeString(term.Surface), html.EscapeString(term.CanonicalDefinition), html.EscapeString(term.AnchorID))
	}
	b.WriteString("</tbody></table></section>")

	for _, candidate := range set.Candidates {
		candidateReport, _ := CandidateReportFor(report.Reports, candidate.ID)
		fmt.Fprintf(&b, "<section class=\"candidate\"><div class=\"candidate-head\"><h2>%s · %s</h2>",
			html.EscapeString(candidate.ReadingLevel.Label), html.EscapeString(candidate.ID))
		badgeClass := "badge ok"
		if !candidateReport.Passed {
			badgeClass = "badge bad"
		}
		fmt.Fprintf(&b, "<span class=\"%s\">%s</span> <span class=\"badge\">seed=%d</span></div>", badgeClass,
			map[bool]string{true: "anchor consistent", false: "anchor mismatch"}[candidateReport.Passed], candidate.Seed)
		fmt.Fprintf(&b, "<p class=\"meta\">%s 术语指纹：<span class=\"mono\">%s</span></p>",
			html.EscapeString(candidate.ReadingLevel.Description), html.EscapeString(candidate.GlossaryFingerprint))

		for _, segment := range orderedSegments(course.Segments) {
			mapping, _ := mappingFor(candidate, segment.ID)
			fmt.Fprintf(&b, "<div class=\"card\"><h3>%d. %s <span class=\"anchor-id\">%s</span></h3><div class=\"pair\">",
				segment.Order, html.EscapeString(segment.Title), html.EscapeString(segment.ID))
			writeHTMLPanel(&b, "原版 · 已锁定", "source", segment.Text)
			writeHTMLPanel(&b, "改写版 · "+candidate.ReadingLevel.Label, candidate.ReadingLevel.ID, mapping.Text)
			b.WriteString("</div>")
			writeHTMLChecks(&b, course, candidateReport, segment)
			b.WriteString("</div>")
		}
		b.WriteString("</section>")
	}

	b.WriteString("<section><h2>审核决定与保存版本</h2><table><thead><tr><th>评审</th><th>候选</th><th>审核人</th><th>决定状态</th><th>阻断段落</th><th>版本</th></tr></thead><tbody>")
	for _, review := range reviews {
		statusClass := "badge"
		if review.Status == ReviewApproved {
			statusClass = "badge ok"
		} else if review.Status == ReviewReturnedForProofread {
			statusClass = "badge warn"
		}
		version := "—"
		if review.VersionID != nil {
			version = *review.VersionID
		}
		blocking := "无"
		if len(review.BlockingSegmentIDs) > 0 {
			blocking = strings.Join(review.BlockingSegmentIDs, ", ")
		}
		fmt.Fprintf(&b, "<tr><td class=\"mono\">%s</td><td class=\"mono\">%s</td><td>%s</td><td><span class=\"%s\">%s</span></td><td>%s</td><td class=\"mono\">%s</td></tr>",
			html.EscapeString(review.ID), html.EscapeString(review.CandidateID), html.EscapeString(review.Reviewer),
			statusClass, html.EscapeString(review.Status), html.EscapeString(blocking), html.EscapeString(version))
	}
	b.WriteString("</tbody></table></section></main><footer class=\"wrap meta\">由 courseanchor 使用 Go 1.24 标准库生成；证据文件包括 course.json、candidates.json、anchor-report.json、reviews.json 与 versions/*.json。</footer></body></html>")
	return b.String()
}

func writeHTMLPanel(b *strings.Builder, title, kind, text string) {
	fmt.Fprintf(b, "<article class=\"panel %s\"><div class=\"panel-head\"><span>%s</span><span>%s</span></div><div class=\"body\"><p class=\"text\">%s</p></div></article>",
		html.EscapeString(kind), html.EscapeString(title), html.EscapeString(kind), html.EscapeString(text))
}

func writeHTMLChecks(b *strings.Builder, course Course, report CandidateReport, segment Segment) {
	segmentCheck, _ := segmentCheckFor(report.SegmentChecks, segment.ID)
	checks := make(map[string]AnchorCheck, len(segmentCheck.AnchorChecks))
	for _, check := range segmentCheck.AnchorChecks {
		checks[check.AnchorID] = check
	}
	anchors := make(map[string]Anchor, len(course.Anchors))
	for _, anchor := range course.Anchors {
		anchors[anchor.ID] = anchor
	}
	b.WriteString("<ul class=\"anchors\">")
	for _, anchorID := range segment.AnchorIDs {
		anchor := anchors[anchorID]
		value := anchor.Value
		if anchor.Kind == "citation" {
			value = anchor.Marker
		}
		label, class := "OK", "ok-text"
		if !checks[anchorID].Passed {
			label, class = "FAIL", "bad-text"
		}
		fmt.Fprintf(b, "<li><span class=\"%s\">%s</span> <span class=\"anchor-id\">%s</span> · %s · %s</li>",
			class, label, html.EscapeString(anchorID), html.EscapeString(anchor.Label), html.EscapeString(value))
	}
	for _, termID := range segment.TermIDs {
		term, _ := FindTerm(course.Terms, termID)
		fmt.Fprintf(b, "<li>统一术语：<span class=\"mono\">%s</span></li>", html.EscapeString(term.Surface))
	}
	if len(segmentCheck.MissingNumberTokens) > 0 || len(segmentCheck.UnexpectedNumberTokens) > 0 ||
		len(segmentCheck.MissingCitationMarkers) > 0 || len(segmentCheck.UnexpectedCitationMarkers) > 0 {
		fmt.Fprintf(b, "<li class=\"bad-text\">数字/引用集合不一致：缺失数字 %s；多余数字 %s；缺失引用 %s；多余引用 %s</li>",
			html.EscapeString(fmt.Sprint(segmentCheck.MissingNumberTokens)),
			html.EscapeString(fmt.Sprint(segmentCheck.UnexpectedNumberTokens)),
			html.EscapeString(fmt.Sprint(segmentCheck.MissingCitationMarkers)),
			html.EscapeString(fmt.Sprint(segmentCheck.UnexpectedCitationMarkers)))
	}
	b.WriteString("</ul>")
}
