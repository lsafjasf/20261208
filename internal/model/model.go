package model

import "time"

// Row 是一次自然语言请求附带的本地 mock 数据行，
// 维度列可为字符串，度量列为数值。
type Row map[string]any

// Explanation 描述表格或图表候选解释的统计口径。
type Explanation struct {
	Text      string `json:"text"`
	Operation string `json:"operation"`
	Field     string `json:"field"`
}

// VizConfig 是与查询版本绑定的可视化配置。
type VizConfig struct {
	ChartType string `json:"chart_type"`
	Dimension string `json:"dimension"`
	Measure   string `json:"measure"`
	Aggregate string `json:"aggregate"`
	Title     string `json:"title"`
}

// Candidate 是为自然语言请求生成的候选查询，携带表格/图口径与可视化配置。
type Candidate struct {
	ID               string      `json:"id"`
	SQL              string      `json:"sql"`
	Rationale        string      `json:"rationale"`
	Viz              VizConfig   `json:"viz"`
	TableExplanation Explanation `json:"table_explanation"`
	ChartExplanation Explanation `json:"chart_explanation"`
}

// Request 是一次自然语言请求及其本地 mock 数据与候选查询。
type Request struct {
	ID         string      `json:"id"`
	Text       string      `json:"text"`
	Rows       []Row       `json:"rows"`
	Candidates []Candidate `json:"candidates"`
	CreatedAt  time.Time   `json:"created_at,omitempty"`
}

// ReplayResult 是候选解释在本地 mock 上逐一回放后的结果。
type ReplayResult struct {
	CandidateID  string             `json:"candidate_id"`
	TableValues  map[string]float64 `json:"table_values"`
	ChartValues  map[string]float64 `json:"chart_values"`
	TableExplain Explanation        `json:"table_explanation"`
	ChartExplain Explanation        `json:"chart_explanation"`
	Viz          VizConfig          `json:"viz"`
	Reconcile    Reconciliation     `json:"reconcile"`
	ReplayedAt   time.Time          `json:"replayed_at"`
}

// Reconciliation 是表格与图口径对照结果。
type Reconciliation struct {
	CandidateID       string                 `json:"candidate_id"`
	CaliberMatch      bool                   `json:"caliber_match"`
	NumericConsistent bool                   `json:"numeric_consistent"`
	Publishable       bool                   `json:"publishable"`
	Conflicts         []KeyValueConflict     `json:"conflicts"`
	Reasons           []string               `json:"reasons"`
	Details           map[string]CellCompare `json:"details"`
}

// CellCompare 是单个维度键下表格值与图值的逐项对照。
type CellCompare struct {
	Key        string  `json:"key"`
	TableValue float64 `json:"table_value"`
	ChartValue float64 `json:"chart_value"`
	Delta      float64 `json:"delta"`
	Consistent bool    `json:"consistent"`
}

// KeyValueConflict 描述一次具体的图内聚合与表格数值冲突。
type KeyValueConflict struct {
	Key        string  `json:"key"`
	TableValue float64 `json:"table_value"`
	ChartValue float64 `json:"chart_value"`
	Delta      float64 `json:"delta"`
	Reason     string  `json:"reason"`
}
