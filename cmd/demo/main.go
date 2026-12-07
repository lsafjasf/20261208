// Command demo walks the full evidence-chain workflow against local mock data:
// baseline ingestion, manual confirmation, re-transcription with locked
// excerpts, review decisions and consistency/conflict reporting.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"evidencechain/internal/clock"
	"evidencechain/internal/fixtures"
	"evidencechain/internal/pipeline"
	"evidencechain/internal/report"
	"evidencechain/internal/store"
	"evidencechain/internal/transcribe"
)

const confidenceThreshold = 0.85

func main() {
	dataDir := flag.String("data", filepath.Join("artifacts", "demo-data"), "JSON data directory")
	flag.Parse()

	ctx := context.Background()
	base := time.Date(2026, 12, 8, 9, 30, 0, 0, time.FixedZone("CST", 8*3600))
	fixed := &clock.Fixed{T: base}

	if err := run(ctx, *dataDir, base, fixed); err != nil {
		fmt.Fprintf(os.Stderr, "demo failed: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dataDir string, base time.Time, clk *clock.Fixed) error {
	repo, err := store.NewJSONStore(dataDir)
	if err != nil {
		return err
	}
	if err := repo.CreateInterview(ctx, store.Interview{
		ID: fixtures.InterviewID, Subject: "项目延期访谈", CreatedAt: clk.Now(),
	}); err != nil {
		return err
	}

	segs := fixtures.Segments(base)

	// 1. Baseline transcription with mock-v1 (contains oral repetitions).
	engineV1 := &transcribe.Engine{Version: fixtures.ModelV1, Now: clk.Now}
	pl := &pipeline.Pipeline{Repo: repo, ASR: engineV1, Clock: clk, ConfidenceThreshold: confidenceThreshold}
	ingestRep, err := pl.Ingest(ctx, fixtures.InterviewID, segs)
	if err != nil {
		return err
	}
	fmt.Println("== 1. 初始转写 (mock-v1) ==")
	printRun(ingestRep)

	// 2. Human confirms excerpts. The low-confidence fragment gets locked.
	clk.Add(time.Minute)
	if _, err := pl.ConfirmExcerpt(ctx, fixtures.InterviewID, "frag-001", "王复核",
		"我觉得延期主要是需求变更太频繁", "需求侧管理失控是主因"); err != nil {
		return err
	}
	lockedFrag, err := pl.ConfirmExcerpt(ctx, fixtures.InterviewID, "frag-002", "王复核",
		"供应商物料交付延迟了两周", "供应链风险需单独跟踪")
	if err != nil {
		return err
	}
	fmt.Printf("\n== 2. 人工摘录已确认；frag-002 锁定=%v (置信度 %.2f) ==\n",
		lockedFrag.Human.Locked, lockedFrag.Machine.Confidence)

	// 3. Re-transcribe with mock-v2. Only changed fragments are restaged.
	clk.Add(2 * time.Minute)
	engineV2 := &transcribe.Engine{Version: fixtures.ModelV2, Now: clk.Now}
	pl.ASR = engineV2
	reRep, err := pl.Retranscribe(ctx, fixtures.InterviewID, segs)
	if err != nil {
		return err
	}
	fmt.Println("\n== 3. 重新转写 (mock-v2)：仅受影响片段重算 ==")
	printRun(reRep)

	notices, err := repo.ListNotices(ctx, fixtures.InterviewID, "frag-002")
	if err != nil {
		return err
	}
	for _, n := range notices {
		fmt.Printf("  变化提示[%s]: %q -> %q, 新置信度=%.2f, 原因=%s\n",
			n.FragmentID, n.OldText, n.NewText, n.NewConfidence, n.Reason)
	}

	// 4. Review decisions: approve one pending result, reject another.
	clk.Add(time.Minute)
	approved, err := pl.Approve(ctx, fixtures.InterviewID, "frag-001")
	if err != nil {
		return err
	}
	if _, err := pl.Reject(ctx, fixtures.InterviewID, "frag-002"); err != nil {
		return err
	}
	fmt.Printf("\n== 4. 人工复核：frag-001 采纳新证据；frag-002 拒绝改动并保留锁定摘录；其余暂存待复核 ==\n")
	fmt.Printf("  frag-001 当前证据=%q\n", approved.Machine.Text)

	// 5. Summary and consistency views.
	clk.Add(time.Minute)
	summary, consistency, err := report.LoadAndReport(ctx, repo, fixtures.InterviewID, clk.Now())
	if err != nil {
		return err
	}
	if err := repo.WriteReport(ctx, fixtures.InterviewID, "summary.json", summary); err != nil {
		return err
	}
	if err := repo.WriteReport(ctx, fixtures.InterviewID, "consistency.json", consistency); err != nil {
		return err
	}
	fmt.Println("\n== 5. 访谈摘要（人工摘录仍保留）与一致性报告 ==")
	for _, item := range summary.Items {
		fmt.Printf("  %s [%s|%s] 证据=%q 置信度=%.2f 摘录=%q 锁定=%v 待复核=%v\n",
			item.FragmentID, item.Topic, item.Person, item.ActiveText, item.Confidence,
			item.ManualExcerpt, item.ExcerptLocked, item.HasPending)
	}
	fmt.Printf("\n  一致证据链 %d 组，冲突证据链 %d 组\n", len(consistency.Consistent), len(consistency.Conflicts))
	for _, g := range consistency.Conflicts {
		fmt.Printf("  冲突: [%s|%s|%s] %v -> %v\n", g.Topic, g.Person, g.Time, g.FragmentIDs, g.Claims)
	}
	fmt.Printf("\nJSON 输出目录: %s\n", filepath.Join(dataDir, "interviews", fixtures.InterviewID))
	return nil
}

func printRun(rep pipeline.RunReport) {
	fmt.Printf("  模型=%s 受影响=%v 暂存待复核=%v 锁定保留=%v 新增未复核=%v 未变化=%v 提示=%d\n",
		rep.ModelVersion, rep.Affected, rep.StagedPending, rep.LockedKept,
		rep.NewUnreviewed, rep.Unchanged, rep.NoticesEmitted)
}
