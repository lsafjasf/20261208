package similar_test

import (
	"testing"

	"decisionledger/internal/similar"
)

func TestSimilarWordingDetectedButUnrelatedTextRejected(t *testing.T) {
	locked := "接口版本应保持在 Go 1.24 标准库，不要增加第三方依赖。"
	near := "接口版本继续锁定在 Go 1.24 标准库，不引入外部依赖。"
	unrelated := "今天先把会议室空调温度调低，再讨论发布窗口。"

	if score := similar.Score(locked, near); score < similar.DefaultThreshold {
		t.Fatalf("相近措辞应被标注，得到 %.3f", score)
	}
	if score := similar.Score(locked, unrelated); score >= similar.DefaultThreshold {
		t.Fatalf("无关发言不应触发相似标注，得到 %.3f", score)
	}
}

func TestFindIsDeterministic(t *testing.T) {
	text := "接口版本继续锁定在 Go 1.24 标准库，不引入外部依赖。"
	candidates := []similar.Candidate{
		{ID: "B", Text: "接口版本应保持在 Go 1.24 标准库，不要增加第三方依赖。"},
		{ID: "A", Text: "接口版本应保持在 Go 1.24 标准库，不要增加第三方依赖。"},
	}
	matches := similar.Find(text, candidates, 0.5)
	if len(matches) != 2 {
		t.Fatalf("应命中两个候选，得到 %#v", matches)
	}
	if matches[0].TargetID != "A" || matches[1].TargetID != "B" {
		t.Fatalf("同分结果必须按 ID 稳定排序，得到 %#v", matches)
	}
}
