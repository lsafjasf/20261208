// Package anonymize 在服务端对每个聚合分组执行最小样本量检查。
// 分组越细越可能直接指向某个具体的人，因此该检查不能放在前端。
package anonymize

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"exportguard/internal/model"
)

// ApprovalMatcher 用于查找对当前查询维度有效且在有效期内的例外审批。
type ApprovalMatcher interface {
	FindValid(tenantID, role, datasetID string, dimensions []string, now time.Time) (model.ExceptionApproval, bool)
}

// Guard 执行逐组最小样本量判定。
type Guard struct {
	minSampleSize int
	approvals     ApprovalMatcher
	now           func() time.Time
}

// NewGuard 构造守卫。minSampleSize 是每个分组允许导出的最小人数。
func NewGuard(minSampleSize int, approvals ApprovalMatcher, now func() time.Time) *Guard {
	if now == nil {
		now = time.Now
	}
	return &Guard{minSampleSize: minSampleSize, approvals: approvals, now: now}
}

// MinSampleSize 返回当前阈值。
func (g *Guard) MinSampleSize() int {
	return g.minSampleSize
}

// Evaluate 对分组逐项判定：
//   - count >= 阈值：正常放行；
//   - count < 阈值且存在绑定该查询维度、当前有效的审批：审批放行，
//     并在结果中保留审批依据与有效期快照；
//   - 否则抑制该分组，聚合值不返回给调用方。
//
// 审批过期后 FindValid 自动落空，分组重新按最小样本量判断。
func (g *Guard) Evaluate(req model.ExportRequest, groups []model.Group) ([]model.GroupDecision, []model.AggregatedGroup, []model.ApprovalBasis) {
	now := g.now()
	decisions := make([]model.GroupDecision, 0, len(groups))
	out := make([]model.AggregatedGroup, 0, len(groups))
	basis := []model.ApprovalBasis{}

	for _, group := range groups {
		key := groupKey(group.Values, req.Dimensions)
		decision := model.GroupDecision{
			Key:    key,
			Values: cloneValues(group.Values),
			Count:  group.Count,
		}
		agg := model.AggregatedGroup{
			Key:    key,
			Values: cloneValues(group.Values),
			Count:  group.Count,
		}

		if group.Count >= g.minSampleSize {
			decision.Decision = model.DecisionAllowed
			decision.Reason = fmt.Sprintf("group size %d meets minimum sample size %d", group.Count, g.minSampleSize)
			value := group.Value
			agg.Value = &value
		} else if approval, ok := g.approvals.FindValid(req.TenantID, req.Role, req.DatasetID, req.Dimensions, now); ok {
			snapshot := model.ApprovalBasis{
				ApprovalID: approval.ID,
				TenantID:   approval.TenantID,
				Role:       approval.Role,
				DatasetID:  approval.DatasetID,
				Dimensions: append([]string(nil), approval.Dimensions...),
				Reason:     approval.Reason,
				ValidFrom:  approval.ValidFrom,
				ValidUntil: approval.ValidUntil,
			}
			basis = append(basis, snapshot)
			decision.Decision = model.DecisionAllowed
			decision.Reason = fmt.Sprintf(
				"group size %d below minimum %d but released by valid approval %s until %s",
				group.Count, g.minSampleSize, approval.ID, approval.ValidUntil,
			)
			decision.ApprovalID = approval.ID
			decision.ApprovalBasis = &snapshot
			value := group.Value
			agg.Value = &value
		} else {
			decision.Decision = model.DecisionSuppressed
			decision.Reason = fmt.Sprintf(
				"group size %d below minimum sample size %d and no valid exception approval",
				group.Count, g.minSampleSize,
			)
			agg.Value = nil
		}

		decisions = append(decisions, decision)
		out = append(out, agg)
	}
	return decisions, out, basis
}

// SuppressedCount 统计被抑制的分组数。
func SuppressedCount(decisions []model.GroupDecision) int {
	count := 0
	for _, d := range decisions {
		if d.Decision == model.DecisionSuppressed {
			count++
		}
	}
	return count
}

func groupKey(values map[string]string, dimensions []string) string {
	keys := append([]string(nil), dimensions...)
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+values[key])
	}
	return strings.Join(parts, "|")
}

func cloneValues(values map[string]string) map[string]string {
	out := make(map[string]string, len(values))
	for k, v := range values {
		out[k] = v
	}
	return out
}
