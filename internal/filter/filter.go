package filter

import (
	"fmt"
	"time"

	"emergencyroute/internal/domain"
)

// Sources 集中管理各数据来源标识，用于展示每项数据的来源。
const (
	SourceResourceRegistry = "mock://registry/emergency-resources"
	SourceTrafficFeed      = "mock://feed/local-congestion"
	SourcePlanner          = "engine://route-planner"
	SourceMonitor          = "engine://plan-monitor"
	SourceManual           = "operator://manual-confirmation"
)

// Criteria 是地点、容量、更新时间三个维度的联合筛选条件。
type Criteria struct {
	AllowedLocations []string
	Demand           int
	MaxResourceAge   time.Duration
	Now              time.Time
}

// Evaluate 对单个资源逐项检查，任一维度不过即整体不合格。
func Evaluate(resource domain.Resource, criteria Criteria) domain.FilterVerdict {
	verdict := domain.FilterVerdict{
		ResourceID: resource.ID,
		Eligible:   true,
	}

	locationOK := false
	for _, allowed := range criteria.AllowedLocations {
		if resource.Location == allowed {
			locationOK = true
			break
		}
	}
	verdict.Checks = append(verdict.Checks, domain.CheckResult{
		Dimension: "location",
		Passed:    locationOK,
		Detail: fmt.Sprintf("resource location %q, allowed %v",
			resource.Location, criteria.AllowedLocations),
		Source:    resource.Source,
		UpdatedAt: resource.UpdatedAt,
	})
	if !locationOK {
		verdict.Eligible = false
		verdict.Reasons = append(verdict.Reasons,
			"location "+resource.Location+" is outside the allowed area")
	}

	capacityOK := resource.CapacityConfirmed && resource.Capacity >= criteria.Demand
	capacityDetail := fmt.Sprintf(
		"capacity=%d confirmed=%v, demand=%d",
		resource.Capacity, resource.CapacityConfirmed, criteria.Demand)
	verdict.Checks = append(verdict.Checks, domain.CheckResult{
		Dimension: "capacity",
		Passed:    capacityOK,
		Detail:    capacityDetail,
		Source:    resource.Source,
		UpdatedAt: resource.UpdatedAt,
	})
	if !resource.CapacityConfirmed {
		verdict.Eligible = false
		verdict.CapacityUnconfirmed = true
		verdict.Reasons = append(verdict.Reasons,
			"capacity is not confirmed; cannot enter the optimal plan regardless of route length")
	} else if resource.Capacity < criteria.Demand {
		verdict.Eligible = false
		verdict.Reasons = append(verdict.Reasons,
			fmt.Sprintf("capacity %d below demand %d", resource.Capacity, criteria.Demand))
	}

	age := criteria.Now.Sub(resource.UpdatedAt)
	freshnessOK := age <= criteria.MaxResourceAge
	verdict.Checks = append(verdict.Checks, domain.CheckResult{
		Dimension: "updatedAt",
		Passed:    freshnessOK,
		Detail: fmt.Sprintf("last updated %s ago, max age %s",
			age.Round(time.Second), criteria.MaxResourceAge),
		Source:    resource.Source,
		UpdatedAt: resource.UpdatedAt,
	})
	if !freshnessOK {
		verdict.Eligible = false
		verdict.Reasons = append(verdict.Reasons,
			"resource data is stale: updated "+resource.UpdatedAt.Format(time.RFC3339))
	}

	return verdict
}

// Eligible 从筛选结论中挑出合格资源，保留结论用于落盘展示来源。
func Eligible(verdicts []domain.FilterVerdict) []domain.FilterVerdict {
	var out []domain.FilterVerdict
	for _, verdict := range verdicts {
		if verdict.Eligible {
			out = append(out, verdict)
		}
	}
	return out
}
