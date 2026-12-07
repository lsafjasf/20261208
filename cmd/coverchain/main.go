// Command coverchain 读取本地 mock 的需求追溯工程，执行孤立项、冲突链接与人工豁免检查，
// 并把撤回链路、豁免依据与覆盖报告写入 JSON 文件。
package main

import (
	"flag"
	"fmt"
	"os"

	"coverchain/internal/coverchain"
)

func main() {
	dataDir := flag.String("data", "testdata/project", "本地 mock 工程目录（items/links/withdrawals/exemptions JSON）")
	outDir := flag.String("out", "artifacts", "报告输出目录")
	generatedAt := flag.String("generated-at", coverchain.DefaultGeneratedAt, "写入报告的 generatedAt 时间戳")
	strict := flag.Bool("strict", false, "存在 error 级发现时以非零码退出")
	flag.Parse()

	bundle, written, err := coverchain.Run(*dataDir, *outDir, *generatedAt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "coverchain 运行失败: %v\n", err)
		os.Exit(1)
	}

	m := bundle.Metrics
	fmt.Printf("coverchain 检查完成：项 %d，链接 %d，发现 %d（error %d / warning %d）\n",
		m.ItemCount, m.LinkCount, m.FindingCount, countSeverity(bundle.Findings, "error"), countSeverity(bundle.Findings, "warning"))
	fmt.Printf("覆盖口径：根 %d，covered %d，withdrawn_exempted %d，coverage %.1f%%，adjusted %.1f%%\n",
		m.RootCount, m.CoveredRootCount, m.ExemptedRootCount, m.CoveragePercent, m.AdjustedCoveragePercent)
	fmt.Printf("完成项口径：原始下游完成 %d，有效可追溯 %d，撤回下陈旧完成 %d；暂停链路 %d，陈旧全完成链路 %d\n",
		m.RawCompletedDownstreamItems, m.EffectiveTraceableCompletedItems, m.StaleCompletedUnderWithdrawal,
		m.PausedUnfinishedChainCount, m.StaleFullyCompletedChainCount)
	for _, path := range written {
		fmt.Println("写出", path)
	}

	if *strict && coverchain.HasErrorFindings(bundle) {
		os.Exit(1)
	}
}

func countSeverity(findings []coverchain.Finding, severity string) int {
	count := 0
	for _, finding := range findings {
		if finding.Severity == severity {
			count++
		}
	}
	return count
}
