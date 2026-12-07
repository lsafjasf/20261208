package model

import "time"

// TimeLayout 是所有 JSON 文件与接口中统一使用的时间格式（UTC）。
const TimeLayout = time.RFC3339

// ExportRequest 是一次汇总导出请求。
type ExportRequest struct {
	TenantID   string   `json:"tenant_id"`
	Role       string   `json:"role"`
	DatasetID  string   `json:"dataset_id"`
	Dimensions []string `json:"dimensions"`
	Metric     string   `json:"metric"`
}

// Group 是按请求维度聚合出的一个切片（分组）。
type Group struct {
	TenantID string            `json:"tenant_id"`
	Values   map[string]string `json:"values"`
	Count    int               `json:"count"`
	Value    float64           `json:"value"`
}

// Decision 标识单个维度或单个分组的服务端判定结果。
type Decision string

const (
	DecisionAllowed    Decision = "allowed"
	DecisionDenied     Decision = "denied"
	DecisionSuppressed Decision = "suppressed"
)

// DimensionCheck 记录对单个「租户+角色+维度」组合的逐项检查结果。
type DimensionCheck struct {
	Dimension string   `json:"dimension"`
	Decision  Decision `json:"decision"`
	Reason    string   `json:"reason"`
}

// GroupDecision 记录单个聚合分组的最小样本量判定与放行依据。
type GroupDecision struct {
	Key           string            `json:"key"`
	Values        map[string]string `json:"values"`
	Count         int               `json:"count"`
	Decision      Decision          `json:"decision"`
	Reason        string            `json:"reason"`
	ApprovalID    string            `json:"approval_id,omitempty"`
	ApprovalBasis *ApprovalBasis    `json:"approval_basis,omitempty"`
}

// AggregatedGroup 是最终可返回给调用方的分组；被抑制时 Value 为空。
type AggregatedGroup struct {
	Key    string            `json:"key"`
	Values map[string]string `json:"values"`
	Count  int               `json:"count"`
	Value  *float64          `json:"value"`
}

// ExportResponse 是导出接口的服务端响应，包含完整判定轨迹。
type ExportResponse struct {
	RequestID       string            `json:"request_id"`
	TenantID        string            `json:"tenant_id"`
	Role            string            `json:"role"`
	DatasetID       string            `json:"dataset_id"`
	Dimensions      []string          `json:"dimensions"`
	Metric          string            `json:"metric"`
	MinSampleSize   int               `json:"min_sample_size"`
	EvaluatedAt     string            `json:"evaluated_at"`
	DimensionChecks []DimensionCheck  `json:"dimension_checks"`
	GroupDecisions  []GroupDecision   `json:"group_decisions"`
	Groups          []AggregatedGroup `json:"groups"`
	SuppressedCount int               `json:"suppressed_count"`
}

// ApprovalBasis 是导出依据中引用的例外审批快照，保留有效期字段，
// 使得审计时可以独立判断该依据在导出时刻是否有效。
type ApprovalBasis struct {
	ApprovalID string   `json:"approval_id"`
	TenantID   string   `json:"tenant_id"`
	Role       string   `json:"role"`
	DatasetID  string   `json:"dataset_id"`
	Dimensions []string `json:"dimensions"`
	Reason     string   `json:"reason"`
	ValidFrom  string   `json:"valid_from"`
	ValidUntil string   `json:"valid_until"`
}

// ExceptionApproval 是绑定查询维度与有效期的例外审批。
type ExceptionApproval struct {
	ID         string   `json:"id"`
	TenantID   string   `json:"tenant_id"`
	Role       string   `json:"role"`
	DatasetID  string   `json:"dataset_id"`
	Dimensions []string `json:"dimensions"`
	Reason     string   `json:"reason"`
	ApprovedBy string   `json:"approved_by"`
	ValidFrom  string   `json:"valid_from"`
	ValidUntil string   `json:"valid_until"`
	CreatedAt  string   `json:"created_at"`
	Revoked    bool     `json:"revoked"`
}

// IsValidAt 判断审批在给定时刻是否处于有效期内且未被吊销。
func (a ExceptionApproval) IsValidAt(now time.Time) bool {
	from, err1 := time.Parse(TimeLayout, a.ValidFrom)
	until, err2 := time.Parse(TimeLayout, a.ValidUntil)
	if err1 != nil || err2 != nil {
		return false
	}
	return !a.Revoked && !now.Before(from) && now.Before(until)
}

// IsExpiredAt 判断审批在给定时刻是否已过期。
func (a ExceptionApproval) IsExpiredAt(now time.Time) bool {
	until, err := time.Parse(TimeLayout, a.ValidUntil)
	if err != nil {
		return true
	}
	return !now.Before(until)
}

// ExportRecord 是一次导出的审计记录。它只用于留痕，服务端永远不会
// 读取历史记录来放行新的导出。
type ExportRecord struct {
	RequestID       string           `json:"request_id"`
	TenantID        string           `json:"tenant_id"`
	Role            string           `json:"role"`
	DatasetID       string           `json:"dataset_id"`
	Dimensions      []string         `json:"dimensions"`
	Metric          string           `json:"metric"`
	MinSampleSize   int              `json:"min_sample_size"`
	EvaluatedAt     string           `json:"evaluated_at"`
	DimensionChecks []DimensionCheck `json:"dimension_checks"`
	GroupDecisions  []GroupDecision  `json:"group_decisions"`
	SuppressedCount int              `json:"suppressed_count"`
	ApprovalBasis   []ApprovalBasis  `json:"approval_basis"`
}
