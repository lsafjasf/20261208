// 课堂录音整理端到端演示：全部使用本地 mock 与 Go 标准库。
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"classroom/internal/domain"
	"classroom/internal/mockas"
	"classroom/internal/retranscribe"
	"classroom/internal/store"
	"classroom/internal/summary"
	"classroom/internal/timeline"
)

func main() {
	out := flag.String("out", "data/project.json", "工程 JSON 输出路径")
	scenario := flag.String("scenario", "boundary_shift", "重转写场景: boundary_shift|text_only|clean")
	flag.Parse()

	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))
	proj := &domain.Project{
		ID: "class-20261208", CreatedAt: now, UpdatedAt: now,
		Audio: domain.Audio{Name: "class-recording.wav", DurationMS: 260_000},
	}

	candidates := mockCandidates()
	if err := timeline.Lock(proj, candidates, now); err != nil {
		log.Fatalf("锁定时间坐标失败: %v", err)
	}
	fmt.Printf("1) 已锁定 %d 个时间坐标\n", len(candidates))

	tr := mockas.NewTranscriber()
	proj.Transcript.Segments = tr.InitialTranscript(proj.Timeline.Ranges)
	fmt.Printf("2) 首轮 mock 转写 %d 段，重叠发言: %s\n",
		len(proj.Transcript.Segments), overlapInfo(proj.Transcript.Segments))

	sm := mockas.NewSummarizer()
	if _, err := summary.Regenerate(proj, sm, nil, now.Add(time.Minute)); err != nil {
		log.Fatalf("首次摘要失败: %v", err)
	}
	fmt.Printf("3) 自动摘要 r%d 已生成，全部进入人工复核\n", proj.Summary.Current.Revision)

	for _, id := range []string{"p_s1", "p_s2", "p_s3", "p_s4", "p_s5", "p_s6"} {
		if err := summary.Resolve(proj, id, domain.StatusAccepted, "人工确认", now.Add(2*time.Minute)); err != nil {
			log.Fatalf("人工确认失败: %v", err)
		}
	}
	proj.Summary.Approved = true
	fmt.Println("4) 六段摘要逐段人工确认，锁定文本")

	manual := now.Add(3 * time.Minute)
	if err := timeline.AdjustSegment(proj, "s6", 220_000, 248_000, manual, "讲师补了一句结尾"); err != nil {
		log.Fatalf("人工调整失败: %v", err)
	}
	fmt.Println("5) 人工调整 s6 起止点，调整记录与锁定坐标同步更新")

	target := domain.TimeRange{ID: "target-s3", StartMS: 85_000, EndMS: 135_000}
	rep, err := retranscribe.Run(proj, tr, target, *scenario, now.Add(4*time.Minute))
	if err != nil {
		log.Fatalf("重转写失败: %v", err)
	}
	fmt.Printf("6) 重转写: 受影响 %v，替换 %v，边界拦截 %d 处\n",
		rep.AffectedIDs, rep.ReplacedIDs, len(rep.Mismatches))

	moved := mismatchIDs(rep.Mismatches)
	srep, err := summary.Regenerate(proj, sm, moved, now.Add(5*time.Minute))
	if err != nil {
		log.Fatalf("摘要重新生成失败: %v", err)
	}
	summary.MarkBoundaryMoved(proj, moved)
	fmt.Printf("7) 摘要 r%d: 旧版本已归档到 history，待人工处理 %d 段，归档=%v\n",
		srep.Revision, srep.NeedsReview, srep.Archived)

	if err := store.Save(*out, proj); err != nil {
		log.Fatalf("写入 JSON 失败: %v", err)
	}
	fmt.Printf("8) 工程已写入 %s\n", *out)

	if len(rep.Mismatches) > 0 {
		fmt.Fprintln(os.Stderr, "提示: 存在相邻发言边界变化，未自动替换，需在界面上人工选择起止点")
	}
}

func mockCandidates() []domain.TimeRange {
	return []domain.TimeRange{
		{ID: "s1", StartMS: 0, EndMS: 30_000},
		{ID: "s2", StartMS: 30_000, EndMS: 65_000, Note: "提问", Overlap: true, OverlapOf: "s3"},
		{ID: "s3", StartMS: 60_000, EndMS: 95_000, Note: "与 s2 重叠", Overlap: true, OverlapOf: "s2"},
		{ID: "s4", StartMS: 95_000, EndMS: 130_000, Note: "概念切换"},
		{ID: "s5", StartMS: 130_000, EndMS: 175_000, Note: "提问"},
		{ID: "s6", StartMS: 175_000, EndMS: 220_000},
	}
}

func overlapInfo(segs []domain.Segment) string {
	for _, seg := range segs {
		if seg.Overlap {
			return fmt.Sprintf("%s 与 %s 交叠", seg.ID, seg.OverlapOf)
		}
	}
	return "无"
}

func mismatchIDs(ms []retranscribe.BoundaryMismatch) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.SegmentID)
	}
	return out
}
