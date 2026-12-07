// Package service 编排服务端导出流程：逐项权限检查 → 聚合 →
// 最小样本量检查 → 依据落盘。任何一步都不读取历史导出结果。
package service

import (
	"errors"
	"fmt"
	"time"

	"exportguard/internal/anonymize"
	"exportguard/internal/datasource"
	"exportguard/internal/id"
	"exportguard/internal/model"
	"exportguard/internal/permission"
	"exportguard/internal/store"
)

// DeniedError 表示请求被服务端策略拒绝。
type DeniedError struct {
	Reasons []model.DimensionCheck
}

func (e *DeniedError) Error() string {
	return fmt.Sprintf("export denied: %d dimension check(s) failed", len(e.Reasons))
}

// Clock 便于测试时控制当前时间。
type Clock func() time.Time

// Service 是导出领域服务。
type Service struct {
	policy    *permission.Policy
	source    datasource.DataSource
	guard     *anonymize.Guard
	approvals *store.ApprovalStore
	records   *store.RecordStore
	now       Clock
}

// New 构造导出服务。
func New(
	policy *permission.Policy,
	source datasource.DataSource,
	approvals *store.ApprovalStore,
	records *store.RecordStore,
	minSampleSize int,
	now Clock,
) *Service {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &Service{
		policy:    policy,
		source:    source,
		guard:     anonymize.NewGuard(minSampleSize, approvals, now),
		approvals: approvals,
		records:   records,
		now:       now,
	}
}

// Approvals 暴露审批存储用于管理接口。
func (s *Service) Approvals() *store.ApprovalStore {
	return s.approvals
}

// Records 暴露导出依据存储用于审计接口。
func (s *Service) Records() *store.RecordStore {
	return s.records
}

// Export 执行一次完整的服务端导出判定。
func (s *Service) Export(req model.ExportRequest) (*model.ExportResponse, error) {
	if err := validateRequest(req); err != nil {
		return nil, err
	}

	// 第一步：租户+角色+维度逐项鉴权，任一拒绝则整体拒绝。
	checks, ok := s.policy.CheckRequest(req)
	if !ok {
		return nil, &DeniedError{Reasons: failedChecks(checks)}
	}

	// 第二步：服务端基于明细数据重新聚合，不信任任何前端结果。
	groups, err := s.source.Aggregate(req.TenantID, req.DatasetID, req.Dimensions, req.Metric)
	if err != nil {
		return nil, fmt.Errorf("aggregate: %w", err)
	}

	// 第三步：逐组最小样本量检查，有效审批才能放行稀少切片。
	decisions, aggregated, basis := s.guard.Evaluate(req, groups)

	resp := &model.ExportResponse{
		RequestID:       id.New("req"),
		TenantID:        req.TenantID,
		Role:            req.Role,
		DatasetID:       req.DatasetID,
		Dimensions:      append([]string(nil), req.Dimensions...),
		Metric:          req.Metric,
		MinSampleSize:   s.guard.MinSampleSize(),
		EvaluatedAt:     s.now().Format(model.TimeLayout),
		DimensionChecks: checks,
		GroupDecisions:  decisions,
		Groups:          aggregated,
		SuppressedCount: anonymize.SuppressedCount(decisions),
	}

	// 第四步：完整判定依据写入 JSON 审计文件，仅留痕，不参与后续放行。
	record := model.ExportRecord{
		RequestID:       resp.RequestID,
		TenantID:        resp.TenantID,
		Role:            resp.Role,
		DatasetID:       resp.DatasetID,
		Dimensions:      resp.Dimensions,
		Metric:          resp.Metric,
		MinSampleSize:   resp.MinSampleSize,
		EvaluatedAt:     resp.EvaluatedAt,
		DimensionChecks: resp.DimensionChecks,
		GroupDecisions:  resp.GroupDecisions,
		SuppressedCount: resp.SuppressedCount,
		ApprovalBasis:   basis,
	}
	if err := s.records.Append(record); err != nil {
		return nil, fmt.Errorf("persist export record: %w", err)
	}
	return resp, nil
}

func validateRequest(req model.ExportRequest) error {
	if req.TenantID == "" {
		return errors.New("tenant_id is required")
	}
	if req.Role == "" {
		return errors.New("role is required")
	}
	if req.DatasetID == "" {
		return errors.New("dataset_id is required")
	}
	if len(req.Dimensions) == 0 {
		return errors.New("dimensions must not be empty")
	}
	if req.Metric == "" {
		return errors.New("metric is required")
	}
	seen := map[string]bool{}
	for _, dim := range req.Dimensions {
		if dim == "" {
			return errors.New("dimension names must not be empty")
		}
		if seen[dim] {
			return fmt.Errorf("duplicate dimension %q", dim)
		}
		seen[dim] = true
	}
	return nil
}

func failedChecks(checks []model.DimensionCheck) []model.DimensionCheck {
	out := []model.DimensionCheck{}
	for _, check := range checks {
		if check.Decision == model.DecisionDenied {
			out = append(out, check)
		}
	}
	return out
}
