package mockas

import (
	"testing"

	"classroom/internal/domain"
)

func TestInitialTranscriptMarksOverlap(t *testing.T) {
	ranges := []domain.TimeRange{
		{ID: "s2", StartMS: 30_000, EndMS: 65_000},
		{ID: "s3", StartMS: 60_000, EndMS: 95_000},
	}
	segs := NewTranscriber().InitialTranscript(ranges)
	if segs[0].Overlap || !segs[1].Overlap || segs[1].OverlapOf != "s2" {
		t.Fatalf("重叠发言标记错误: %+v", segs)
	}
}

func TestRetranscribeOnlyAffected(t *testing.T) {
	ranges := []domain.TimeRange{
		{ID: "s2", StartMS: 30_000, EndMS: 65_000},
		{ID: "s3", StartMS: 60_000, EndMS: 95_000},
	}
	segs, err := NewTranscriber().Retranscribe(ranges, "boundary_shift")
	if err != nil {
		t.Fatal(err)
	}
	if segs[0].EndMS != 65_800 {
		t.Fatalf("边界漂移 mock 不符合预期: %d", segs[0].EndMS)
	}
	if segs[1].EndMS != 95_000 {
		t.Fatal("只有首个受影响段应漂移边界")
	}
}

func TestSummarizerFlagsConceptAndQuestion(t *testing.T) {
	segs := []domain.Segment{
		{ID: "s1", Text: "先复习函数。"},
		{ID: "s2", Text: "接下来切换到递归这个新概念。"},
		{ID: "s3", Text: "谁能举个例子？"},
	}
	paras := NewSummarizer().Draft(segs)
	if paras[0].Note != "" {
		t.Fatal("与提问不相邻的语句不应被标注")
	}
	if paras[2].Note == "" {
		t.Fatal("提问本身必须标注")
	}
	if paras[1].Note == "" {
		t.Fatal("提问起点的相邻语句（s2）也应被标注")
	}
	for _, para := range paras {
		if para.Status != domain.StatusPending {
			t.Fatal("自动摘要不得直接成为可信结论")
		}
	}
}
