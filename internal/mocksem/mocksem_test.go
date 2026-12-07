package mocksem

import (
	"testing"

	"questionclusters/internal/domain"
)

func TestPolysemyFallbackAndDisambiguation(t *testing.T) {
	analyzer := New()

	ambiguous := analyzer.AnalyzeAmbiguous(domain.Question{ID: "a", Text: "这个指针没看懂"})
	if !IsPolysemous(ambiguous) {
		t.Fatalf("缺少上下文时应标记多义，got %+v", ambiguous.Concepts)
	}

	resolved := analyzer.Analyze(ambiguous)
	concept := FirstConcept(resolved)
	if concept != "指针(待消歧)" {
		t.Fatalf("无上下文重标注仍应兜底，got %s", concept)
	}

	withMemory := analyzer.Analyze(domain.Question{ID: "b", Text: "指针地址和内存布局怎么理解"})
	if got := FirstConcept(withMemory); got != "指针地址与解引用" {
		t.Fatalf("上下文消歧失败，got %s", got)
	}

	withVM := analyzer.Analyze(domain.Question{ID: "c", Text: "指针和虚拟内存映射的关系"})
	if got := FirstConcept(withVM); got != "虚拟内存地址映射" {
		t.Fatalf("更具体的上下文规则应优先，got %s", got)
	}
}

func TestAmbiguousKeepsCandidate(t *testing.T) {
	analyzer := New()
	question := analyzer.AnalyzeAmbiguous(domain.Question{ID: "a", Text: "指针接收者为nil的方法调用"})
	if len(question.Concepts) < 2 {
		t.Fatalf("歧义口径应保留兜底概念与候选概念，got %d", len(question.Concepts))
	}
	if !question.Concepts[0].Polysemy {
		t.Fatalf("主概念应为多义兜底，got %+v", question.Concepts[0])
	}
	var hasCandidate bool
	for _, concept := range question.Concepts[1:] {
		if concept.Name == "nil指针接收者" {
			hasCandidate = true
		}
	}
	if !hasCandidate {
		t.Fatalf("候选概念 nil指针接收者 未保留: %+v", question.Concepts)
	}
}

func TestSimilarityAndTokenize(t *testing.T) {
	tokensA := Tokenize("指针地址")
	tokensB := Tokenize("指针地址和内存")
	score := Similarity(tokensA, tokensB)
	if score <= 0 || score > 1 {
		t.Fatalf("Jaccard 越界: %f", score)
	}
	if Similarity(nil, tokensB) != 0 {
		t.Fatalf("空集合相似度应为 0")
	}
}

func TestDeterministic(t *testing.T) {
	analyzer := New()
	question := domain.Question{ID: "a", Text: "闭包捕获变量逃逸与goroutine循环"}
	first := analyzer.Analyze(question)
	second := analyzer.Analyze(question)
	if len(first.Concepts) != len(second.Concepts) {
		t.Fatalf("重复标注结果不一致")
	}
	for index := range first.Concepts {
		if first.Concepts[index].Name != second.Concepts[index].Name {
			t.Fatalf("重复标注顺序不稳定")
		}
	}
}
