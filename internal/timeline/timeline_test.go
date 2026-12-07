package timeline

import (
	"strings"
	"testing"
	"time"

	"classroom/internal/domain"
)

func TestValidateCandidates(t *testing.T) {
	base := []domain.TimeRange{
		{ID: "a", StartMS: 0, EndMS: 1000},
		{ID: "b", StartMS: 1000, EndMS: 2000},
	}
	if err := ValidateCandidates(base, 5000); err != nil {
		t.Fatalf("合法候选段被拒: %v", err)
	}

	cases := []struct {
		name   string
		ranges []domain.TimeRange
		want   string
	}{
		{"起点晚于终点", []domain.TimeRange{{ID: "a", StartMS: 2000, EndMS: 1000}}, "起点必须早于终点"},
		{"超出音频", []domain.TimeRange{{ID: "a", StartMS: 0, EndMS: 9000}}, "超出音频总长"},
		{"未声明重叠", []domain.TimeRange{
			{ID: "a", StartMS: 0, EndMS: 1000},
			{ID: "b", StartMS: 900, EndMS: 2000},
		}, "未声明的重叠"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateCandidates(tc.ranges, 5000)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("期望包含 %q 的错误，得到 %v", tc.want, err)
			}
		})
	}
}

func TestDeclaredOverlapAllowed(t *testing.T) {
	ranges := []domain.TimeRange{
		{ID: "a", StartMS: 0, EndMS: 1000, Overlap: true, OverlapOf: "b"},
		{ID: "b", StartMS: 900, EndMS: 2000, Overlap: true, OverlapOf: "a"},
	}
	if err := ValidateCandidates(ranges, 5000); err != nil {
		t.Fatalf("显式声明的重叠发言应被放行: %v", err)
	}
}

func TestLockAndAdjust(t *testing.T) {
	now := time.Now()
	p := &domain.Project{
		Audio: domain.Audio{DurationMS: 5000},
		Transcript: domain.Transcript{Segments: []domain.Segment{
			{ID: "a", StartMS: 0, EndMS: 1000, Text: "旧"},
			{ID: "b", StartMS: 1000, EndMS: 2000, Text: "旧"},
		}},
	}
	ranges := []domain.TimeRange{
		{ID: "a", StartMS: 0, EndMS: 1000},
		{ID: "b", StartMS: 1000, EndMS: 2000},
	}
	if err := Lock(p, ranges, now); err != nil {
		t.Fatalf("锁定失败: %v", err)
	}
	if err := AdjustSegment(p, "b", 1200, 1800, now, "微调"); err != nil {
		t.Fatalf("人工调整失败: %v", err)
	}
	if p.Transcript.Segments[1].StartMS != 1200 {
		t.Fatal("发言段边界未更新")
	}
	if p.Timeline.Ranges[1].StartMS != 1200 {
		t.Fatal("锁定坐标未同步更新")
	}
	if len(p.Transcript.Adjustments) != 1 {
		t.Fatal("调整留痕缺失")
	}
}

func TestAdjustRejectsOverlap(t *testing.T) {
	now := time.Now()
	p := &domain.Project{
		Audio: domain.Audio{DurationMS: 5000},
		Timeline: domain.Timeline{Locked: true, Ranges: []domain.TimeRange{
			{ID: "a", StartMS: 0, EndMS: 1000},
			{ID: "b", StartMS: 1000, EndMS: 2000},
		}},
		Transcript: domain.Transcript{Segments: []domain.Segment{
			{ID: "a", StartMS: 0, EndMS: 1000},
			{ID: "b", StartMS: 1000, EndMS: 2000},
		}},
	}
	err := AdjustSegment(p, "b", 500, 1500, now, "")
	if err == nil || !strings.Contains(err.Error(), "重叠") {
		t.Fatalf("期望重叠错误，得到 %v", err)
	}
}
