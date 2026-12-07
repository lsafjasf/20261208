// Package evidence 生成跨课程相似旁证。
// 旁证只描述“别的课程里也出现了相似措辞”，
// 由调用方单独存放，绝不喂给聚簇引擎：相同措辞在不同课程
// 可能对应完全不同的概念缺口，不能据此合并。
package evidence

import (
	"sort"

	"questionclusters/internal/domain"
	"questionclusters/internal/mocksem"
)

// BuildLinks 扫描跨课程问题对，相似度达到 minScore 才记录。
// 输出按问题 ID、对方 ID 排序，保证可重放。
func BuildLinks(questions []domain.Question, minScore float64) []domain.QuestionLink {
	var links []domain.QuestionLink
	for i := range questions {
		for j := i + 1; j < len(questions); j++ {
			a, b := questions[i], questions[j]
			if a.CourseID == b.CourseID {
				continue
			}
			score := mocksem.Similarity(a.Tokens, b.Tokens)
			if score < minScore {
				continue
			}
			link := domain.QuestionLink{
				QuestionID:  a.ID,
				OtherID:     b.ID,
				CourseID:    a.CourseID,
				OtherCourse: b.CourseID,
				Score:       score,
				Reason:      reasonFor(a, b),
			}
			links = append(links, link)
		}
	}

	sort.SliceStable(links, func(i, j int) bool {
		if links[i].QuestionID != links[j].QuestionID {
			return links[i].QuestionID < links[j].QuestionID
		}
		return links[i].OtherID < links[j].OtherID
	})
	return links
}

// reasonFor 强调旁证不代表概念相同：仅说明措辞接近，
// 并附上各自 mock 概念（若有），方便人工判断概念缺口差异。
func reasonFor(a, b domain.Question) string {
	conceptA := mocksem.FirstConcept(a)
	conceptB := mocksem.FirstConcept(b)
	if conceptA == "" {
		conceptA = "未标注"
	}
	if conceptB == "" {
		conceptB = "未标注"
	}
	return "跨课程措辞相似，仅作旁证；各自概念：" + conceptA + " / " + conceptB
}
