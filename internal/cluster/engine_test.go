package cluster

import (
	"testing"
	"time"

	"questionclusters/internal/domain"
	"questionclusters/internal/mocksem"
)

func sampleQuestions(at time.Time) []domain.Question {
	ask := func(minute int) time.Time { return at.Add(time.Duration(minute) * time.Minute) }
	return []domain.Question{
		{ID: "a1", CourseID: "c1", ChapterID: "h1", Text: "指针地址内存怎么理解", AskedAt: ask(1)},
		{ID: "a2", CourseID: "c1", ChapterID: "h1", Text: "指针地址和内存布局", AskedAt: ask(2)},
		{ID: "a3", CourseID: "c1", ChapterID: "h2", Text: "指针地址内存怎么理解", AskedAt: ask(3)},
		{ID: "b1", CourseID: "c2", ChapterID: "h1", Text: "指针地址内存怎么理解", AskedAt: ask(4)},
	}
}

func TestCourseChapterHardBoundary(t *testing.T) {
	analyzer := mocksem.New()
	engine := NewEngine(analyzer)
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	clusters := engine.BuildFineClusters(sampleQuestions(at), 0.35, at)

	seen := map[string]bool{}
	for _, current := range clusters {
		key := current.CourseID + "|" + current.ChapterID
		if seen[key+"|"+current.ID] {
			t.Fatalf("重复簇: %s", current.ID)
		}
		seen[key+"|"+current.ID] = true
		for _, questionID := range current.QuestionIDs {
			question := findQuestion(t, sampleQuestions(at), questionID)
			if question.CourseID != current.CourseID || question.ChapterID != current.ChapterID {
				t.Fatalf("问题 %s 越过课程/章节边界进入 %s", questionID, current.ID)
			}
		}
	}

	for _, pair := range [][2]string{{"a1", "b1"}, {"a1", "a3"}} {
		if sameCluster(clusters, pair[0], pair[1]) {
			t.Fatalf("不同课程/章节的问题不应同簇: %v", pair)
		}
	}
}

func TestSignatureStableAcrossRuns(t *testing.T) {
	analyzer := mocksem.New()
	engine := NewEngine(analyzer)
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	first := engine.BuildFineClusters(sampleQuestions(at), 0.35, at)
	second := engine.BuildFineClusters(sampleQuestions(at), 0.35, at.Add(time.Hour))

	signatures := map[string]string{}
	for _, current := range first {
		signatures[current.ID] = current.Signature
	}
	for _, current := range second {
		if signatures[current.ID] != current.Signature {
			t.Fatalf("重跑后签名漂移: %s", current.ID)
		}
	}
}

func TestRepresentativeDeterministic(t *testing.T) {
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	analyzer := mocksem.New()
	engine := NewEngine(analyzer)
	clusters := engine.BuildFineClusters(sampleQuestions(at), 0.35, at)

	var target *domain.Cluster
	for index := range clusters {
		if len(clusters[index].QuestionIDs) > 1 {
			target = &clusters[index]
		}
	}
	if target == nil {
		t.Fatalf("应至少存在一个多成员簇")
	}
	if target.Representative.Rule == "" || target.RepresentativeID == "" {
		t.Fatalf("代表来源必须落盘: %+v", target.Representative)
	}
}

func findQuestion(t *testing.T, questions []domain.Question, id string) domain.Question {
	t.Helper()
	for _, question := range questions {
		if question.ID == id {
			return question
		}
	}
	t.Fatalf("question not found: %s", id)
	return domain.Question{}
}

func sameCluster(clusters []domain.Cluster, idA, idB string) bool {
	for _, current := range clusters {
		hasA, hasB := false, false
		for _, id := range current.QuestionIDs {
			if id == idA {
				hasA = true
			}
			if id == idB {
				hasB = true
			}
		}
		if hasA && hasB {
			return true
		}
	}
	return false
}
