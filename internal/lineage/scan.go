package lineage

import "sort"

// ReferencingCaller 记录一个仍指向旧指标的调用方，
// 以及该引用沿血缘被验证到的依赖路径。
type ReferencingCaller struct {
	Caller         Caller     `json:"caller"`
	ViaPath        []string   `json:"viaPath"`
	ViaPathEdge    []EdgeKind `json:"viaPathEdges"`
	DirectMetricID string     `json:"directMetricId"`
}

// ScanReferences 扫描所有仍指向 target 旧指标的报表、图表与定时任务。
//
// 调用方既可能直接引用 target，也可能引用 target 的别名或派生指标；
// 后者通过血缘反向依赖被识别。已经改指向替代指标（Migrated=true）的
// 调用方不会出现在结果中——结果只保留仍指向旧指标的调用方。
func (g *Graph) ScanReferences(target string) []ReferencingCaller {
	// target 及其全部下游依赖（含别名、派生）都算“仍指向旧指标”。
	inScope := map[string]bool{target: true}
	for _, dependent := range g.Dependents(target) {
		inScope[dependent] = true
	}

	var found []ReferencingCaller
	for _, caller := range g.registry.Callers {
		if caller.Migrated || !inScope[caller.MetricID] {
			continue
		}
		path := g.DependencyPath(caller.MetricID, target)
		found = append(found, ReferencingCaller{
			Caller:         caller,
			ViaPath:        path,
			ViaPathEdge:    g.EdgeKindsOnPath(path),
			DirectMetricID: caller.MetricID,
		})
	}

	sort.Slice(found, func(i, j int) bool {
		return found[i].Caller.ID < found[j].Caller.ID
	})
	return found
}

// Metric 按 ID 查找指标定义，找不到时返回 false。
func (g *Graph) Metric(id string) (Metric, bool) {
	for _, metric := range g.registry.Metrics {
		if metric.ID == id {
			return metric, true
		}
	}
	return Metric{}, false
}
