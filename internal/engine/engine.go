package engine

import (
	"fmt"
	"time"

	"emergencyroute/internal/domain"
	"emergencyroute/internal/filter"
	"emergencyroute/internal/router"
	"emergencyroute/internal/store"
)

// PlanID 由起终点与资源唯一确定，同一方案的后续版本复用该 ID。
func PlanID(origin, destination, resourceID string) string {
	return origin + "->" + destination + ":" + resourceID
}

// Recommendation 是一轮推荐的输入快照。
type Recommendation struct {
	Origin      string
	Destination string
	Demand      int
	Edges       []domain.Edge
	Resources   []domain.Resource
	Criteria    filter.Criteria
	Now         time.Time
}

// Recommend 执行联合筛选与寻路，产出待追加的推荐版本。
// 容量未确认的资源即使路线最短也不会被标记为最优。
func Recommend(input Recommendation, existing []domain.PlanVersion) ([]domain.PlanVersion, error) {
	graph := router.NewGraph(input.Edges)

	var verdicts []domain.FilterVerdict
	for _, resource := range input.Resources {
		verdicts = append(verdicts, filter.Evaluate(resource, input.Criteria))
	}

	type candidate struct {
		resource domain.Resource
		route    *domain.Route
	}
	var eligible []candidate
	var unconfirmed []candidate

	for _, resource := range input.Resources {
		route := graph.Find(input.Origin, resource.Location)
		if route == nil {
			continue
		}
		verdict := findVerdict(verdicts, resource.ID)
		if verdict == nil || !verdict.Eligible {
			if verdict != nil && verdict.CapacityUnconfirmed {
				unconfirmed = append(unconfirmed, candidate{resource: resource, route: route})
			}
			continue
		}
		eligible = append(eligible, candidate{resource: resource, route: route})
	}

	bestIndex := -1
	for i, item := range eligible {
		if bestIndex == -1 || item.route.TotalCost < eligible[bestIndex].route.TotalCost {
			bestIndex = i
		}
	}

	var versions []domain.PlanVersion
	emit := func(item candidate, optimal bool) {
		planID := PlanID(input.Origin, input.Destination, item.resource.ID)
		if state, ok := store.Replay(existing)[planID]; ok &&
			state.IsActive() && router.SameRoute(state.Latest.Route, item.route) {
			return
		}
		versions = append(versions, domain.PlanVersion{
			PlanID:      planID,
			PlanVersion: store.NextPlanVersion(existing, planID),
			Kind:        domain.KindRecommend,
			Status:      domain.StatusActive,
			Origin:      input.Origin,
			Destination: input.Destination,
			ResourceID:  item.resource.ID,
			Route:       item.route,
			Optimal:     optimal,
			Verdicts:    verdicts,
			Source:      filter.SourcePlanner,
			CreatedAt:   input.Now,
		})
	}

	for i, item := range eligible {
		emit(item, i == bestIndex)
	}
	for _, item := range unconfirmed {
		emit(item, false)
	}
	return versions, nil
}

// Monitor 持续监测仍然有效的方案（含人工确认过的方案）。
// 交通中断导致不可达、或重算路线发生变化时，原方案标记失效并返回新版本。
func Monitor(
	existing []domain.PlanVersion,
	edges []domain.Edge,
	resources []domain.Resource,
	now time.Time,
) []domain.PlanVersion {
	graph := router.NewGraph(edges)
	resourceByID := make(map[string]domain.Resource, len(resources))
	for _, resource := range resources {
		resourceByID[resource.ID] = resource
	}

	var invalidations []domain.PlanVersion
	for _, state := range store.Replay(existing) {
		if !state.IsActive() {
			continue
		}
		latest := state.Latest
		resource, ok := resourceByID[latest.ResourceID]
		if !ok {
			continue
		}

		current := graph.Find(latest.Origin, resource.Location)
		reason := ""
		switch {
		case current == nil:
			reason = "external traffic feed interruption: route is no longer reachable"
		case !router.SameRoute(current, latest.Route):
			reason = "route changed after congestion update; original plan is superseded"
		default:
			continue
		}

		invalidations = append(invalidations, domain.PlanVersion{
			PlanID:      latest.PlanID,
			PlanVersion: state.PlanVersion + 1,
			Kind:        domain.KindInvalid,
			Status:      domain.StatusInvalid,
			Origin:      latest.Origin,
			Destination: latest.Destination,
			ResourceID:  latest.ResourceID,
			Optimal:     false,
			Reason:      reason,
			Source:      filter.SourceMonitor,
			CreatedAt:   now,
		})
	}
	return invalidations
}

// Confirm 对仍有效的方案追加人工确认版本；已失效的方案不允许确认。
func Confirm(existing []domain.PlanVersion, planID, operator string, now time.Time) (domain.PlanVersion, error) {
	state, ok := store.Replay(existing)[planID]
	if !ok {
		return domain.PlanVersion{}, fmt.Errorf("plan %q does not exist", planID)
	}
	if !state.IsActive() {
		return domain.PlanVersion{}, fmt.Errorf("plan %q is %s and cannot be confirmed", planID, state.Status)
	}
	latest := state.Latest
	return domain.PlanVersion{
		PlanID:      planID,
		PlanVersion: state.PlanVersion + 1,
		Kind:        domain.KindConfirm,
		Status:      domain.StatusConfirmed,
		Origin:      latest.Origin,
		Destination: latest.Destination,
		ResourceID:  latest.ResourceID,
		Route:       latest.Route,
		Optimal:     latest.Optimal,
		Reason:      "manually confirmed by " + operator,
		Source:      filter.SourceManual,
		CreatedAt:   now,
	}, nil
}

func findVerdict(verdicts []domain.FilterVerdict, resourceID string) *domain.FilterVerdict {
	for i := range verdicts {
		if verdicts[i].ResourceID == resourceID {
			return &verdicts[i]
		}
	}
	return nil
}
