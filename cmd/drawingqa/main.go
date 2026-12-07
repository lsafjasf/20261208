// Command drawingqa 在本地 mock 数据上回放图纸标注，
// 按 项目+专业+修订 交叉过滤校验历史问答，并输出可追溯 JSON 报告。
package main

import (
	"flag"
	"fmt"
	"os"

	"drawingqa/internal/mockstore"
	"drawingqa/internal/report"
	"drawingqa/internal/verify"
)

func main() {
	dataDir := flag.String("data", "data/mock", "本地 mock 数据目录")
	outPath := flag.String("out", "artifacts/verification_report.json", "追溯报告输出路径")
	flag.Parse()

	if err := run(*dataDir, *outPath); err != nil {
		fmt.Fprintf(os.Stderr, "drawingqa: %v\n", err)
		os.Exit(1)
	}
}

func run(dataDir, outPath string) error {
	store, err := mockstore.Open(dataDir)
	if err != nil {
		return err
	}
	verifier := verify.New(store)
	builder := report.NewBuilder(verifier)

	// 每个专业 × 每张图纸的现行修订都执行一次交叉过滤查询，
	// 把跨专业/跨修订的近似命中显式记录为 rejected。
	proj := store.Project()
	for _, d := range proj.Drawings {
		q := verifier.Query(proj.ID, d.Discipline, d.DrawingNo, d.CurrentRev)
		builder.AddFilter(q)
	}

	verdicts := verifier.VerifyAll()
	rep := builder.Build(proj, verdicts)
	if err := report.Write(outPath, rep); err != nil {
		return err
	}

	fmt.Printf("项目 %s（%d 个专业）校验完成: 可采信 %d, 证据过期 %d, 失效 %d\n",
		proj.ID, len(proj.Disciplines), rep.Summary.Valid, rep.Summary.Stale, rep.Summary.Invalid)
	fmt.Printf("追溯报告（含专业过滤与修订坐标并列）: %s\n", outPath)
	return nil
}
