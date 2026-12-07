package lineage

// EdgeKind 描述血缘边的类型。
type EdgeKind string

const (
	// EdgeAlias 表示 from 是 to 的别名（同一口径的另一个名字）。
	EdgeAlias EdgeKind = "alias"
	// EdgeDerived 表示 from 由 to 派生计算而来。
	EdgeDerived EdgeKind = "derived"
)

// Edge 是一条从指标 from 指向指标 to 的血缘边。
type Edge struct {
	From string   `json:"from"`
	To   string   `json:"to"`
	Kind EdgeKind `json:"kind"`
}

// CallerKind 描述引用方的类型。
type CallerKind string

const (
	CallerReport  CallerKind = "report"
	CallerChart   CallerKind = "chart"
	CallerCronjob CallerKind = "cronjob"
)

// Caller 是一个对指标的引用方（报表、图表或定时任务）。
// Migrated 为 true 表示该调用方已经改指向替代指标，不再指向旧指标。
type Caller struct {
	ID       string     `json:"id"`
	Kind     CallerKind `json:"kind"`
	Name     string     `json:"name"`
	MetricID string     `json:"metricId"`
	Migrated bool       `json:"migrated"`
}

// Metric 是一个被治理的指标。
type Metric struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// LegacyExplanation 是旧解释，迁移清单产出时不会覆盖它。
	LegacyExplanation string `json:"legacyExplanation"`
}

// Registry 汇总一次治理所需的全部 mock 数据。
type Registry struct {
	Metrics []Metric `json:"metrics"`
	Edges   []Edge   `json:"edges"`
	Callers []Caller `json:"callers"`
}

// Graph 是基于 Registry 构建的血缘图。
type Graph struct {
	registry Registry
	// outgoing[from] 列出从 from 出发的边。
	outgoing map[string][]Edge
	// incoming[to] 列出指向 to 的边。
	incoming map[string][]Edge
}
