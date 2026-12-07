package bank

import (
	"strings"
	"testing"
)

func TestMergeDoesNotDedupeByStemOnly(t *testing.T) {
	input := Bank{Questions: []Question{
		{ID: "q-a", Stem: "1+1 等于多少？", Answer: "2", KnowledgePoint: "算术", Courses: []string{"数学"}},
		{ID: "q-b", Stem: "1+1 等于多少?", Answer: "10", KnowledgePoint: "算术", Courses: []string{"计算机"}},
		{ID: "q-c", Stem: "1 + 1 等于多少？", Answer: "2", KnowledgePoint: "二进制运算", Courses: []string{"计算机"}},
		{ID: "q-d", Stem: " 1+1等于多少? ", Answer: "2", KnowledgePoint: "算术", Courses: []string{"数学"}},
	}}

	merged, report := Merge(input)

	if report.InputQuestions != 4 || len(merged.Questions) != 3 {
		t.Fatalf("input=%d output=%d, want 4 -> 3", report.InputQuestions, len(merged.Questions))
	}
	if report.DuplicatesMerged != 1 {
		t.Fatalf("duplicates merged = %d, want 1", report.DuplicatesMerged)
	}

	ref := findQuestion(t, merged, "q-a")
	if len(ref.SourceIDs) != 2 {
		t.Fatalf("source IDs = %v, want canonical plus duplicate", ref.SourceIDs)
	}

	answerVariant := findQuestion(t, merged, "q-b")
	if answerVariant.Variant == nil {
		t.Fatal("q-b was not retained as a variant")
	}
	if answerVariant.Variant.AnswerDifference.Reference != "2" ||
		answerVariant.Variant.AnswerDifference.Variant != "10" {
		t.Fatalf("answer difference = %+v", answerVariant.Variant.AnswerDifference)
	}
	if len(answerVariant.Variant.ApplicableCourses) != 1 ||
		answerVariant.Variant.ApplicableCourses[0] != "计算机" {
		t.Fatalf("applicable courses = %v", answerVariant.Variant.ApplicableCourses)
	}

	kpVariant := findQuestion(t, merged, "q-c")
	if kpVariant.Variant == nil {
		t.Fatal("q-c was not retained as a variant")
	}
	if !strings.Contains(kpVariant.Variant.AnswerDifference.Note, "知识点不同") {
		t.Fatalf("knowledge-point difference note = %q", kpVariant.Variant.AnswerDifference.Note)
	}
}

func TestMergeExactDuplicateUnionsMetadata(t *testing.T) {
	merged, report := Merge(
		Bank{Name: "A", Questions: []Question{
			{ID: "a", Stem: "HTTP 404 表示什么？", Answer: "资源未找到", KnowledgePoint: "HTTP", Courses: []string{"网络"}},
		}},
		Bank{Name: "B", Questions: []Question{
			{ID: "b", Stem: "HTTP 404 表示什么?", Answer: "资源未找到", KnowledgePoint: "HTTP", Courses: []string{"软件工程"}},
			{ID: "b2", Stem: "HTTP404表示什么？", Answer: "资源未找到", KnowledgePoint: "HTTP", Courses: []string{"网络"}},
		}},
	)

	if len(merged.Questions) != 1 || report.DuplicatesMerged != 2 {
		t.Fatalf("output=%d duplicates=%d, want 1 and 2", len(merged.Questions), report.DuplicatesMerged)
	}
	q := merged.Questions[0]
	if len(q.Courses) != 2 {
		t.Fatalf("courses = %v, want union", q.Courses)
	}
	if len(q.SourceIDs) != 3 {
		t.Fatalf("source IDs = %v, want all three records", q.SourceIDs)
	}
}

func TestMergeIsIdempotentForRetainedVariants(t *testing.T) {
	first, _ := Merge(Bank{Questions: []Question{
		{ID: "base", Stem: "同一道题", Answer: "甲", KnowledgePoint: "知识点", Courses: []string{"课程 A"}},
		{ID: "variant", Stem: "同一道题", Answer: "乙", KnowledgePoint: "知识点", Courses: []string{"课程 B"}},
	}})

	second, report := Merge(first)
	if len(second.Questions) != 2 || report.DuplicatesMerged != 0 {
		t.Fatalf("second merge output=%d duplicates=%d", len(second.Questions), report.DuplicatesMerged)
	}
	variant := findQuestion(t, second, "variant")
	if variant.Variant == nil || variant.Variant.ReferenceID != "base" {
		t.Fatalf("variant marker was not retained: %+v", variant.Variant)
	}
}

func TestVariantCourseSignatureBlocksMerge(t *testing.T) {
	diff := AnswerDifference{Reference: "2", Variant: "2"}
	input := Bank{Questions: []Question{
		{ID: "base", Stem: "答案相同但课程不同", Answer: "2", KnowledgePoint: "算术"},
		{ID: "v1", Stem: "答案相同但课程不同", Answer: "2", KnowledgePoint: "算术", Courses: []string{"课程 A"},
			Variant: &Variant{GroupID: "g", ReferenceID: "base", AnswerDifference: diff, ApplicableCourses: []string{"课程 A"}}},
		{ID: "v2", Stem: "答案相同但课程不同", Answer: "2", KnowledgePoint: "算术", Courses: []string{"课程 B"},
			Variant: &Variant{GroupID: "g", ReferenceID: "base", AnswerDifference: diff, ApplicableCourses: []string{"课程 B"}}},
	}}

	merged, _ := Merge(input)
	if len(merged.Questions) != 3 {
		t.Fatalf("output=%d, variant course markers must prevent merging", len(merged.Questions))
	}
	for _, id := range []string{"v1", "v2"} {
		if q := findQuestion(t, merged, id); q.Variant == nil {
			t.Fatalf("%s lost its variant marker", id)
		}
	}
}

func findQuestion(t *testing.T, b Bank, id string) Question {
	t.Helper()
	for _, q := range b.Questions {
		if q.ID == id {
			return q
		}
	}
	t.Fatalf("question %s not found in %v", id, questionIDs(b))
	return Question{}
}

func questionIDs(b Bank) []string {
	out := make([]string, 0, len(b.Questions))
	for _, q := range b.Questions {
		out = append(out, q.ID)
	}
	return out
}
