package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"synthgov/internal/datagen"
	"synthgov/internal/governance"
	"synthgov/internal/privacy"
)

const outDir = "output"

func main() {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	if err := run(now); err != nil {
		fmt.Fprintln(os.Stderr, "运行失败:", err)
		os.Exit(1)
	}
}

func run(now time.Time) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	// 1. 本地 mock 构造真实样本与两个候选合成批次。
	real := datagen.RealSamples()
	risky := datagen.RiskyBatch(real)
	clean := datagen.CleanBatch(real)
	batches := []datagen.Batch{risky, clean}
	fmt.Printf("== 本地 mock 数据 ==\n真实样本 %d 条；候选批次 %s(%d条)、%s(%d条)\n\n",
		len(real), risky.ID, len(risky.Records), clean.ID, len(clean.Records))

	// 2. 三项联合检查：生成分布、重复指纹、敏感模式。
	th := privacy.DefaultThresholds()
	reports := map[string]privacy.Report{}
	for _, b := range batches {
		rep := privacy.CheckBatch(real, b, th)
		reports[b.ID] = rep
		printReport(rep)
		if err := writeJSON(filepath.Join(outDir, "report-"+b.ID+".json"), rep); err != nil {
			return err
		}
	}

	// 3. 批准用途与接收方绑定，写入 JSON。
	regPath := filepath.Join(outDir, "approvals.json")
	reg, err := governance.LoadRegistry(regPath)
	if err != nil {
		return err
	}
	if err := reg.Grant(governance.Approval{
		BatchID: clean.ID, Purpose: clean.Purpose, Recipient: clean.Recipient,
		ApprovedAt: now, ExpiresAt: now.Add(30 * 24 * time.Hour), Approver: "dpo@local",
	}); err != nil {
		return err
	}
	fmt.Println("== 批准登记 ==")
	fmt.Printf("批次 %s 绑定用途 %s / 接收方 %s，已写入 %s\n\n",
		clean.ID, clean.Purpose, clean.Recipient, regPath)

	// 4. 准入裁决：一致放行、变更拒批、风险批次拦截。
	ledger, err := governance.LoadLedger(filepath.Join(outDir, "quarantine.json"))
	if err != nil {
		return err
	}
	cases := []governance.AdmissionRequest{
		{BatchID: clean.ID, Purpose: "model-training", Recipient: "team-research"},
		{BatchID: clean.ID, Purpose: "model-training", Recipient: "team-ads"},
		{BatchID: clean.ID, Purpose: "external-sharing", Recipient: "team-research"},
		{BatchID: risky.ID, Purpose: "model-training", Recipient: "team-research"},
	}
	fmt.Println("== 准入裁决 ==")
	for _, req := range cases {
		dec := governance.Evaluate(req, reg, ledger, reports, now)
		printDecision(dec)
	}

	// 5. 清除真实样本，追溯隔离派生内容并持久化。
	purged := real[0].ID
	entry := ledger.PurgeSample(purged, batches, now)
	if err := ledger.Save(); err != nil {
		return err
	}
	fmt.Printf("\n== 追溯隔离 ==\n清除真实样本 %s，隔离派生记录 %v，隔离批次 %v，已写入 %s\n",
		purged, entry.DerivedRecordIDs, entry.BatchIDs, filepath.Join(outDir, "quarantine.json"))

	dec := governance.Evaluate(
		governance.AdmissionRequest{BatchID: clean.ID, Purpose: "model-training", Recipient: "team-research"},
		reg, ledger, reports, now)
	printDecision(dec)
	return nil
}
