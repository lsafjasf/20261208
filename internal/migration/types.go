// Package migration 按迁移批次执行旧指标下线检查。
package migration

import "metricmigration/internal/lineage"

// CheckStatus 是单个旧指标的检查结论。
type CheckStatus string

const (
	// StatusBlocked 表示仍有调用方引用旧指标，下线请求被阻断。
	StatusBlocked CheckStatus = "blocked"
	// StatusAllowed 表示引用已清空，可以停用旧指标。
	StatusAllowed CheckStatus = "deactivate_allowed"
)

// ItemSpec 描述一个待迁移的旧指标及其替代口径。
type ItemSpec struct {
	// OldMetricID 是被治理的旧指标 ID。
	OldMetricID string
	// ReplacementMetricID 是替代口径的指标 ID。
	ReplacementMetricID string
	// Confirmer 是替代口径的确认人。
	Confirmer string
	// OwnerConfirmed 表示负责人是否已确认口径可替换。
	// 确认只代表口径可替换，不代表迁移已经完成。
	OwnerConfirmed bool
	// DeactivateRequested 表示负责人是否点击了下线。
	DeactivateRequested bool
}

// Batch 是一批一起执行检查的迁移项。
type Batch struct {
	ID    string
	Items []ItemSpec
}

// CheckItem 是单个旧指标的检查结果，会落入迁移清单 JSON。
type CheckItem struct {
	OldMetricID         string                      `json:"oldMetricId"`
	OldMetricName       string                      `json:"oldMetricName"`
	LegacyExplanation   string                      `json:"legacyExplanation"`
	ReplacementMetricID string                      `json:"replacementMetricId"`
	Confirmer           string                      `json:"confirmer"`
	OwnerConfirmed      bool                        `json:"ownerConfirmed"`
	MigrationComplete   bool                        `json:"migrationComplete"`
	DeactivateRequested bool                        `json:"deactivateRequested"`
	Status              CheckStatus                 `json:"status"`
	Reason              string                      `json:"reason"`
	DependentMetrics    []string                    `json:"dependentMetrics"`
	RemainingCallers    []lineage.ReferencingCaller `json:"remainingCallers"`
}

// BatchResult 是一个批次的检查结果。
type BatchResult struct {
	BatchID      string      `json:"batchId"`
	Items        []CheckItem `json:"items"`
	BlockedCount int         `json:"blockedCount"`
	AllowedCount int         `json:"allowedCount"`
}

// Checklist 是最终落成的迁移清单文件内容。
type Checklist struct {
	Batches []BatchResult `json:"batches"`
}
