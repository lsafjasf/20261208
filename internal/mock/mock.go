package mock

import (
	"fmt"
	"time"

	"peerreview/internal/domain"
)

const WorkID = "work-city-walk"

func Reviewers() []string {
	return []string{"reviewer-lin", "reviewer-bao", "reviewer-wu", "reviewer-chen"}
}

func InitialWork(at time.Time) domain.Work {
	revision := domain.WorkRevision{
		WorkID:  WorkID,
		Version: 1,
		Note:    "初稿",
		Paragraphs: []domain.Paragraph{
			paragraph("p-intro", 1, "城市步行与公共交通的衔接，决定了通勤者是否愿意放弃短途驾车。"),
			paragraph("p-analysis", 2, "现有换乘点主要服务早晚高峰，步行距离和遮阴条件却很少被纳入规划。"),
			paragraph("p-conclusion", 3, "建议把步行连续性、换乘时间和候车环境放在同一张评估表中。"),
		},
		CreatedAt: at,
	}
	return domain.Work{
		ID:             WorkID,
		Title:          "城市步行与公共交通衔接",
		CurrentVersion: 1,
		Revisions:      []domain.WorkRevision{revision},
	}
}

// RevisionV2 keeps p-intro, rewrites p-analysis, removes p-conclusion and adds
// p-case. It lets the demo show that only affected anchors expire.
func RevisionV2(at time.Time) domain.WorkRevision {
	return domain.WorkRevision{
		WorkID:  WorkID,
		Version: 2,
		Note:    "按评审意见更新论据并删去旧结论",
		Paragraphs: []domain.Paragraph{
			paragraph("p-intro", 1, "城市步行与公共交通的衔接，决定了通勤者是否愿意放弃短途驾车。"),
			paragraph("p-analysis", 2, "调查显示，换乘点早晚高峰的步行距离平均为 420 米，遮阴覆盖率不足三成。"),
			paragraph("p-case", 3, "以滨河站为例，增设连续遮阴和 180 秒换乘信号后，步行换乘人数上升了 18%。"),
		},
		CreatedAt: at,
	}
}

func paragraph(id string, index int, text string) domain.Paragraph {
	return domain.Paragraph{
		AnchorID:    id,
		Index:       index,
		Text:        text,
		ContentHash: domain.HashText(text),
	}
}

// CommentFor returns one of two nearly identical local-mock comments. The
// duplication is deliberate: the same reviewer should not gain extra weight by
// submitting the lookalike wording through a repeated assignment.
func CommentFor(anchorID string, variant int) string {
	options := map[string][]string{
		"p-intro": {
			"开头交代了研究背景，观点清楚；如果能补一张现状数据表会更有说服力。",
			"开头背景交代清楚，观点明确；若能补一张现状数据表，说服力会更强。",
		},
		"p-analysis": {
			"第 2 段提出了换乘建议，但论据主要停留在描述，缺少高峰时段的数据支撑。",
			"第 2 段的换乘建议方向正确，不过论据偏描述，最好补充高峰时段数据。",
		},
		"p-conclusion": {
			"结论把步行与公交衔接起来了，与上文呼应；建议补充实施优先级。",
			"结论将步行和公交衔接起来，与上文一致；建议再写明实施优先级。",
		},
		"p-case": {
			"新增案例有具体数字，能支撑观点；建议说明调查口径和样本范围。",
			"新增案例给出了具体数字，可以支撑观点；若能说明调查口径和样本范围会更好。",
		},
	}
	list := options[anchorID]
	if len(list) == 0 {
		return "这段内容读起来完整，但请补充与当前修订一致的证据。"
	}
	if variant < 0 {
		variant = -variant
	}
	return list[variant%len(list)]
}

func CommentSet(revision domain.WorkRevision) []string {
	out := make([]string, 0, len(revision.Paragraphs)*2)
	for _, p := range revision.Paragraphs {
		out = append(out, CommentFor(p.AnchorID, 0))
		out = append(out, CommentFor(p.AnchorID, 1))
	}
	return out
}

func MustReviewer(index int) string {
	reviewers := Reviewers()
	if index < 0 || index >= len(reviewers) {
		panic(fmt.Sprintf("mock reviewer index %d out of range", index))
	}
	return reviewers[index]
}
