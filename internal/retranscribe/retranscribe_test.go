package retranscribe

import (
	"testing"
	"time"

	"classroom/internal/domain"
	"classroom/internal/mockas"
)

func lockedProject() *domain.Project {
	return &domain.Project{
		Audio: domain.Audio{DurationMS: 200_000},
		Timeline: domain.Timeline{Locked: true, Ranges: []domain.TimeRange{
			{ID: "s1", StartMS: 0, EndMS: 30_000},
			{ID: "s2", StartMS: 30_000, EndMS: 60_000},
			{ID: "s3", StartMS: 60_000, EndMS: 90_000},
		}},
	}
}

func TestRunOnlyReplacesAffectedSegments(t *testing.T) {
	p := lockedProject()
	tr := mockas.NewTranscriber()
	p.Transcript.Segments = tr.InitialTranscript(p.Timeline.Ranges)
	original := p.Transcript.Segments[0].Text

	rep, err := Run(p, tr, domain.TimeRange{ID: "t", StartMS: 55_000, EndMS: 95_000}, "text_only", time.Now())
	if err != nil {
		t.Fatalf("重转写失败: %v", err)
	}
	if len(rep.AffectedIDs) != 2 || rep.AffectedIDs[0] != "s2" {
		t.Fatalf("受影响段计算错误: %v", rep.AffectedIDs)
	}
	if len(rep.ReplacedIDs) != 2 || len(rep.Mismatches) != 0 {
		t.Fatalf("应只替换受影响段: %+v", rep)
	}
	if p.Transcript.Segments[0].Text != original {
		t.Fatal("未受影响段被改动")
	}
	if p.Transcript.Segments[1].Revision != 2 {
		t.Fatal("受影响段未替换为修订版")
	}
}

func TestRunBlocksBoundaryShift(t *testing.T) {
	p := lockedProject()
	tr := mockas.NewTranscriber()
	p.Transcript.Segments = tr.InitialTranscript(p.Timeline.Ranges)
	lockedEnd := p.Transcript.Segments[1].EndMS

	rep, err := Run(p, tr, domain.TimeRange{ID: "t", StartMS: 55_000, EndMS: 95_000}, "boundary_shift", time.Now())
	if err != nil {
		t.Fatalf("边界变化应通过 Report 返回而不是报错中断: %v", err)
	}
	if len(rep.Mismatches) != 1 || rep.Mismatches[0].SegmentID != "s2" {
		t.Fatalf("应拦截 s2 的边界变化: %+v", rep.Mismatches)
	}
	if p.Transcript.Segments[1].EndMS != lockedEnd {
		t.Fatal("边界变化被自动套用，锁定坐标遭到覆盖")
	}
	if p.Transcript.Segments[2].Revision != 2 {
		t.Fatal("同批中边界未变的段应照常替换")
	}
}

func TestRunRequiresLockedTimeline(t *testing.T) {
	p := lockedProject()
	p.Timeline.Locked = false
	_, err := Run(p, mockas.NewTranscriber(), domain.TimeRange{StartMS: 0, EndMS: 1000}, "clean", time.Now())
	if err == nil {
		t.Fatal("未锁定时间坐标时应拒绝重转写")
	}
}
