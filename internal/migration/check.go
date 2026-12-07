package migration

import (
	"fmt"

	"metricmigration/internal/lineage"
)

// Run 按迁移批次逐项执行检查，仅依赖 Go 标准库与传入的血缘图。
func Run(graph *lineage.Graph, batches []Batch) Checklist {
	checklist := Checklist{Batches: make([]BatchResult, 0, len(batches))}
	for _, batch := range batches {
		checklist.Batches = append(checklist.Batches, RunBatch(graph, batch))
	}
	return checklist
}

// RunBatch 执行单个批次的检查。
func RunBatch(graph *lineage.Graph, batch Batch) BatchResult {
	result := BatchResult{
		BatchID: batch.ID,
		Items:   make([]CheckItem, 0, len(batch.Items)),
	}
	for _, spec := range batch.Items {
		item := checkOne(graph, spec)
		result.Items = append(result.Items, item)
		switch item.Status {
		case StatusBlocked:
			result.BlockedCount++
		case StatusAllowed:
			result.AllowedCount++
		}
	}
	return result
}

func checkOne(graph *lineage.Graph, spec ItemSpec) CheckItem {
	metric, ok := graph.Metric(spec.OldMetricID)
	if !ok {
		panic(fmt.Sprintf("migration: unknown old metric %q", spec.OldMetricID))
	}

	// 沿数据血缘找出全部依赖（别名、派生）。
	dependents := graph.Dependents(spec.OldMetricID)
	// 引用扫描：只保留仍指向旧指标的调用方，已迁移的调用方不在其中。
	remaining := graph.ScanReferences(spec.OldMetricID)
	if dependents == nil {
		dependents = []string{}
	}
	if remaining == nil {
		remaining = []lineage.ReferencingCaller{}
	}

	// 迁移完成的判定是引用清空，而不是负责人确认。
	complete := len(remaining) == 0

	item := CheckItem{
		OldMetricID:         spec.OldMetricID,
		OldMetricName:       metric.Name,
		LegacyExplanation:   metric.LegacyExplanation,
		ReplacementMetricID: spec.ReplacementMetricID,
		Confirmer:           spec.Confirmer,
		OwnerConfirmed:      spec.OwnerConfirmed,
		MigrationComplete:   complete,
		DeactivateRequested: spec.DeactivateRequested,
		DependentMetrics:    dependents,
		RemainingCallers:    remaining,
	}

	switch {
	case spec.DeactivateRequested && !complete:
		// 仍被报表、图表或定时任务引用的旧指标，
		// 不能因为负责人点了下线就被停用。
		item.Status = StatusBlocked
		item.Reason = fmt.Sprintf(
			"仍有 %d 个调用方（报表/图表/定时任务）指向旧指标，下线请求被阻断；负责人确认仅代表口径可替换，不代表迁移完成",
			len(remaining),
		)
	case complete:
		item.Status = StatusAllowed
		item.Reason = "引用扫描未发现仍指向旧指标的调用方，可以停用"
	default:
		// 未请求下线但仍有残留引用：同样标记阻断，提示迁移未完成。
		item.Status = StatusBlocked
		item.Reason = fmt.Sprintf(
			"迁移尚未完成，仍有 %d 个调用方指向旧指标",
			len(remaining),
		)
	}
	return item
}
