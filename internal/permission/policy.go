// Package permission 在服务端对「租户 + 角色 + 维度」组合逐项鉴权。
// 鉴权不依赖前端传入的任何标记，前端绕过无法影响这里的判定。
package permission

import (
	"fmt"
	"sort"

	"exportguard/internal/model"
)

// Grant 描述一条服务端权限矩阵条目。
type Grant struct {
	TenantID   string
	Role       string
	DatasetID  string
	Dimensions []string
}

// Policy 是内存中的服务端权限矩阵。
type Policy struct {
	grants map[string]map[string]map[string]map[string]bool
}

// NewPolicy 根据权限条目构建策略。
func NewPolicy(grants []Grant) *Policy {
	p := &Policy{grants: map[string]map[string]map[string]map[string]bool{}}
	for _, g := range grants {
		if p.grants[g.TenantID] == nil {
			p.grants[g.TenantID] = map[string]map[string]map[string]bool{}
		}
		if p.grants[g.TenantID][g.Role] == nil {
			p.grants[g.TenantID][g.Role] = map[string]map[string]bool{}
		}
		if p.grants[g.TenantID][g.Role][g.DatasetID] == nil {
			p.grants[g.TenantID][g.Role][g.DatasetID] = map[string]bool{}
		}
		for _, d := range g.Dimensions {
			p.grants[g.TenantID][g.Role][g.DatasetID][d] = true
		}
	}
	return p
}

// CanAccess 判断单个维度是否被授权。
func (p *Policy) CanAccess(tenantID, role, datasetID, dimension string) bool {
	roles := p.grants[tenantID]
	if roles == nil {
		return false
	}
	datasets := roles[role]
	if datasets == nil {
		return false
	}
	dims := datasets[datasetID]
	if dims == nil {
		return false
	}
	return dims[dimension]
}

// CheckRequest 对请求中的每个维度逐项检查；任何一项拒绝都会在结果中
// 明确标注，并通过 ok=false 让上层整体拒绝该请求。
func (p *Policy) CheckRequest(req model.ExportRequest) (checks []model.DimensionCheck, ok bool) {
	ok = true
	for _, dim := range req.Dimensions {
		check := model.DimensionCheck{Dimension: dim}
		if p.CanAccess(req.TenantID, req.Role, req.DatasetID, dim) {
			check.Decision = model.DecisionAllowed
			check.Reason = "server policy grants this tenant+role+dimension"
		} else {
			check.Decision = model.DecisionDenied
			check.Reason = fmt.Sprintf(
				"server policy denies role %q in tenant %q on dimension %q",
				req.Role, req.TenantID, dim,
			)
			ok = false
		}
		checks = append(checks, check)
	}
	return checks, ok
}

// DefaultGrants 返回内置的服务端权限矩阵。
func DefaultGrants() []Grant {
	return []Grant{
		{
			TenantID:   "t-acme",
			Role:       "analyst",
			DatasetID:  "people",
			Dimensions: []string{"region", "department", "job_level", "city"},
		},
		{
			TenantID:   "t-acme",
			Role:       "viewer",
			DatasetID:  "people",
			Dimensions: []string{"region", "department"},
		},
		{
			TenantID:   "t-globex",
			Role:       "analyst",
			DatasetID:  "people",
			Dimensions: []string{"region", "department"},
		},
	}
}

// SortedDimensions 返回排序后的维度副本，用于审批匹配等场景。
func SortedDimensions(dims []string) []string {
	out := append([]string(nil), dims...)
	sort.Strings(out)
	return out
}
