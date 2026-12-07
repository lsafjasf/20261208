package evidence

import (
	"testing"
	"time"

	"questionclusters/internal/domain"
	"questionclusters/internal/mocksem"
)

func TestOnlyCrossCourseLinks(t *testing.T) {
	analyzer := mocksem.New()
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	questions := analyzer.AnalyzeAll([]domain.Question{
		{ID: "a1", CourseID: "c1", ChapterID: "h1", Text: "指针地址和虚拟内存映射", AskedAt: at},
		{ID: "a2", CourseID: "c1", ChapterID: "h1", Text: "指针地址和虚拟内存映射", AskedAt: at},
		{ID: "b1", CourseID: "c2", ChapterID: "h9", Text: "指针地址和虚拟内存映射", AskedAt: at},
	})

	links := BuildLinks(questions, 0.1)
	for _, link := range links {
		if link.CourseID == link.OtherCourse {
			t.Fatalf("同课程问题对不应成为跨课程旁证: %+v", link)
		}
		if link.Reason == "" || link.Score < 0.1 {
			t.Fatalf("旁证必须带原因与阈值内分数: %+v", link)
		}
	}
	if len(links) != 2 {
		t.Fatalf("c1 的两条问题各应与 c2 产生一条旁证，got %d", len(links))
	}
}

func TestLinksDeterministic(t *testing.T) {
	analyzer := mocksem.New()
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	questions := analyzer.AnalyzeAll([]domain.Question{
		{ID: "a1", CourseID: "c1", ChapterID: "h1", Text: "进程调度状态切换", AskedAt: at},
		{ID: "b1", CourseID: "c2", ChapterID: "h2", Text: "进程调度状态切换", AskedAt: at},
	})
	first := BuildLinks(questions, 0.1)
	second := BuildLinks(questions, 0.1)
	if len(first) != len(second) || first[0].QuestionID != second[0].QuestionID {
		t.Fatalf("旁证输出不稳定")
	}
}
