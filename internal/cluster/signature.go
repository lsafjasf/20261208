package cluster

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"

	"questionclusters/internal/domain"
)

// FineSignature 是细簇的确定性身份：同一 (课程, 章节, 概念)
// 在任意重跑中都得到同一签名，人工命名借此稳定挂回。
func FineSignature(courseID, chapterID, concept string) string {
	hash := sha256.Sum256([]byte(courseID + "|" + chapterID + "|" + concept))
	return hex.EncodeToString(hash[:])[:12]
}

// FineID 是细簇的可读 ID。
func FineID(courseID, chapterID, concept string) string {
	hash := sha256.Sum256([]byte(courseID + "|" + chapterID + "|" + concept))
	return "fc-" + hex.EncodeToString(hash[:])[:8]
}

// MergeID 为人工合并生成确定性 ID，成员簇签名排序后再哈希，
// 使相同参与方的重复合并得到同一 ID。
func MergeID(clusterIDs []string) string {
	sorted := append([]string(nil), clusterIDs...)
	sort.Strings(sorted)
	hash := sha256.Sum256([]byte("merge:" + strings.Join(sorted, "|")))
	return "mc-" + hex.EncodeToString(hash[:])[:8]
}

// PickRepresentative 按确定性规则选代表：
// 先取 mock 概念置信度最高者，再按提问时间、ID 兜底，保证可重放。
func PickRepresentative(members []domain.Question) (domain.Question, domain.RepSource) {
	if len(members) == 0 {
		return domain.Question{}, domain.RepSource{}
	}
	chosen := members[0]
	score := func(question domain.Question) float64 {
		if len(question.Concepts) == 0 {
			return 0
		}
		return question.Concepts[0].Confidence
	}
	for _, question := range members[1:] {
		switch {
		case score(question) > score(chosen):
			chosen = question
		case score(question) == score(chosen) && question.AskedAt.Before(chosen.AskedAt):
			chosen = question
		case score(question) == score(chosen) && question.AskedAt.Equal(chosen.AskedAt) && question.ID < chosen.ID:
			chosen = question
		}
	}
	return chosen, domain.RepSource{
		Rule:       "highest_confidence_then_earliest",
		Confidence: score(chosen),
		Detail:     "本地 mock 概念置信度优先，同分取最早提问，再以 ID 兜底",
	}
}
