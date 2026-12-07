package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"freshnesssync/internal/scenario"
)

func main() {
	directory := flag.String("dir", "artifacts", "JSON 产物输出目录")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	result, err := scenario.Run(ctx, scenario.DefaultOptions(*directory))
	if err != nil {
		fmt.Fprintf(os.Stderr, "新鲜度同步演示失败: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("新鲜度恢复场景已完成，产物目录: %s\n", result.Directory)
	fmt.Printf("过期来源: %v\n", result.StaleReport.Summary.StaleSourceCount)
	fmt.Printf("过期下游对象: %d 个；最终完成 %d/%d\n",
		result.FinalReport.Summary.StaleDownstreamCount,
		result.FinalReport.Summary.CompleteDownstreamCount,
		result.FinalReport.Summary.DownstreamCount,
	)
	fmt.Printf("失败回执: %d 条；恢复回执 %s\n", len(result.FailedReceipts), result.RecoveryReceipt.ID)
	fmt.Printf("增量同步: 新增 %v；变化 %v；保留 %v\n",
		result.RecoveryReceipt.AddedRecordIDs,
		result.RecoveryReceipt.ChangedRecordIDs,
		result.RecoveryReceipt.PreservedRecordIDs,
	)
	for _, path := range result.WrittenFiles {
		fmt.Printf("  - %s\n", path)
	}
}
