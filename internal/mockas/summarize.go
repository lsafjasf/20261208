package mockas

import (
	"strings"

	"classroom/internal/domain"
)

type Summarizer struct{}

func NewSummarizer() *Summarizer { return &Summarizer{} }

// Draft 生成自动摘要草稿。自动摘要不能直接信任：
// 所有段落默认待人工复核，概念切换和提问起点还会额外标注，
// 因为这两类信息经常藏在相邻语句里。
func (s *Summarizer) Draft(segs []domain.Segment) []domain.SummaryParagraph {
	questionIDs := map[string]bool{}
	switchIDs := map[string]bool{}
	for i, seg := range segs {
		switch {
		case strings.Contains(seg.Text, "切换") || strings.Contains(seg.Text, "新概念"):
			switchIDs[seg.ID] = true
		case strings.Contains(seg.Text, "？") || strings.Contains(seg.Text, "谁"):
			questionIDs[seg.ID] = true
			// 提问起点常藏在上一句里，把相邻语句也圈出来。
			if i > 0 {
				questionIDs[segs[i-1].ID] = true
			}
		}
	}
	out := make([]domain.SummaryParagraph, 0, len(segs))
	for _, seg := range segs {
		para := domain.SummaryParagraph{
			ID: "p_" + seg.ID, Text: summarizeText(seg.Text),
			SegmentIDs: []string{seg.ID},
			Status:     domain.StatusPending,
		}
		switch {
		case switchIDs[seg.ID]:
			para.Note = "检测到概念切换，需人工确认边界"
		case questionIDs[seg.ID]:
			para.Note = "提问起点可能位于相邻语句，需人工确认"
		}
		out = append(out, para)
	}
	return out
}

func summarizeText(text string) string {
	text = strings.TrimSuffix(text, "（重转写校对）")
	r := []rune(text)
	if len(r) <= 18 {
		return text
	}
	return string(r[:18]) + "…"
}
