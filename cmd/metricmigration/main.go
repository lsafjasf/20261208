// 指标迁移检查工具：基于本地 mock 的两条血缘，按迁移批次执行检查，
// 并把迁移清单落成 JSON 文件（Go 1.24，仅使用标准库）。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"metricmigration/internal/batchplan"
	"metricmigration/internal/checklist"
	"metricmigration/internal/lineage"
	"metricmigration/internal/migration"
	"metricmigration/internal/mockdata"
)

func main() {
	out := flag.String("out", "artifacts/migration_checklist.json", "迁移清单 JSON 输出路径")
	flag.Parse()

	registry := mockdata.Registry()
	graph := lineage.Build(registry)

	list := migration.Run(graph, batchplan.Batches())

	dir, name := filepath.Split(*out)
	if dir == "" {
		dir = "."
	}
	path, err := checklist.WriteJSON(dir, name, list)
	if err != nil {
		fmt.Fprintf(os.Stderr, "写入迁移清单失败: %v\n", err)
		os.Exit(1)
	}

	printSummary(path, list)
}

func printSummary(path string, list migration.Checklist) {
	fmt.Printf("迁移清单已写入: %s\n", path)
	for _, batch := range list.Batches {
		fmt.Printf("批次 %s: 阻断 %d 项, 允许停用 %d 项\n",
			batch.BatchID, batch.BlockedCount, batch.AllowedCount)
		for _, item := range batch.Items {
			fmt.Printf("  - %s [%s] 残留调用方=%d 迁移完成=%t\n",
				item.OldMetricID, item.Status,
				len(item.RemainingCallers), item.MigrationComplete)
		}
	}
}
