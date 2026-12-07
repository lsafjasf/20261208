package summary

import (
	"testing"
	"time"

	"classroom/internal/domain"
	"classroom/internal/mockas"
)

func sampleProject() *domain.Project {
	return &domain.Project{
		Timeline: domain.Timeline{Locked: true},
		Transcript: domain.Transcript{Segments: []domain.Segment{
			{ID: "s1", StartMS: 0, EndMS: 1000, Text: "先复习函数定义。"},
			{ID: "s2", StartMS: 1000, EndMS: 2000, Text: "接下来切换到递归这个新概念。"},
			{ID: "s3", StartMS: 2000, EndMS: 3000, Text: "谁能举个递归的例子？"},
		}},
	}
}

func TestDraftNeverTrusted(t *testing.T) {
	p := sampleProject()
	sm := mockas.NewSummarizer()
	rep, err := Regenerate(p, sm, nil, time.Now())
	if err != nil {
		t.Fatalf("首次生成失败: %v", err)
	}
	if rep.NeedsReview != len(p.Summary.Current.Paragraphs) {
		t.Fatal("自动摘要段落必须全部进入人工复核")
	}
	if p.Summary.Current.Paragraphs[1].Note == "" || p.Summary.Current.Paragraphs[2].Note == "" {
		t.Fatal("概念切换与提问起点应被显式标注")
	}
}

func TestRegenerateArchivesOldVersion(t *testing.T) {
	p := sampleProject()
	sm := mockas.NewSummarizer()
	now := time.Now()
	if _, err := Regenerate(p, sm, nil, now); err != nil {
		t.Fatal(err)
	}
	if err := Resolve(p, "p_s1", domain.StatusAccepted, "确认", now); err != nil {
		t.Fatal(err)
	}
	rep, err := Regenerate(p, sm, nil, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Archived || len(p.Summary.History) != 1 || p.Summary.History[0].Revision != 1 {
		t.Fatal("旧摘要版本必须先归档到 history 随 JSON 落盘")
	}
	if p.Summary.Current.Revision != 2 {
		t.Fatal("新版本修订号未递增")
	}
	if p.Summary.Approved {
		t.Fatal("重新生成后审批状态必须重置")
	}
}

func TestBoundaryMovedFallsBackToManual(t *testing.T) {
	p := sampleProject()
	sm := mockas.NewSummarizer()
	now := time.Now()
	if _, err := Regenerate(p, sm, nil, now); err != nil {
		t.Fatal(err)
	}
	if _, err := Regenerate(p, sm, []string{"s2"}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	para := p.Summary.Current.Paragraphs[1]
	if para.Status != domain.StatusBlocked {
		t.Fatalf("边界变化段应退回人工选择，实际状态 %s", para.Status)
	}

	MarkBoundaryMoved(p, []string{"s3"})
	if p.Summary.Current.Paragraphs[2].Status != domain.StatusBlocked {
		t.Fatal("重转写拦截结果应能驱动摘要段落阻断")
	}
	if err := Resolve(p, "p_s2", domain.StatusAccepted, "人工选择保留新边界", now); err != nil {
		t.Fatalf("人工处理应能解除阻断: %v", err)
	}
}
