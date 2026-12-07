package main

import (
	"fmt"
	"slices"
)

// ActivityAction classifies a plan activity under the new version.
type ActivityAction string

const (
	ActionKeep    ActivityAction = "keep"    // 保留
	ActionReorder ActivityAction = "reorder" // 重排
	ActionReplace ActivityAction = "replace" // 替换
)

// PlanItem is one activity entry in a plan's revision scope.
type PlanItem struct {
	ActivityID string         `json:"activityId"`
	Action     ActivityAction `json:"action"`
	Reason     string         `json:"reason"`
}

// PlanScope is the revision scope for one lesson plan.
type PlanScope struct {
	PlanID string     `json:"planId"`
	Title  string     `json:"title"`
	Items  []PlanItem `json:"items"`
}

// ImpactReport is the full propagation result.
type ImpactReport struct {
	Diff               VersionDiff `json:"diff"`
	AffectedObjectives []string    `json:"affectedObjectives"`
	AffectedChapters   []string    `json:"affectedChapters"`
	AffectedActivities []string    `json:"affectedActivities"`
	PlanScopes         []PlanScope `json:"planScopes"`
	PreservedClasses   []string    `json:"preservedClasses"`
}

// propagateImpact walks objectives -> chapters -> activities -> dependency
// edges, then derives the per-plan revision scope. Completed classes are
// never touched: they keep their original records.
func propagateImpact(oldV, newV CurriculumVersion, d VersionDiff, plans []LessonPlan, sessions []ClassSession) ImpactReport {
	objHit := map[string]bool{}
	for _, id := range d.ChangedObjectives {
		objHit[id] = true
	}
	for _, id := range d.AddedObjectives {
		objHit[id] = true
	}
	for _, id := range d.RemovedObjectives {
		objHit[id] = true
	}

	chHit := map[string]bool{}
	for _, id := range d.ChangedChapters {
		chHit[id] = true
	}
	for _, ch := range newV.Chapters {
		for _, oid := range ch.ObjectiveIDs {
			if objHit[oid] {
				chHit[ch.ID] = true
			}
		}
	}

	actHit := map[string]bool{}
	for _, id := range d.ChangedActivities {
		actHit[id] = true
	}
	for _, id := range d.RemovedActivities {
		actHit[id] = true
	}
	for _, a := range newV.Activities {
		if chHit[a.ChapterID] {
			actHit[a.ID] = true
		}
		for _, oid := range a.ObjectiveIDs {
			if objHit[oid] {
				actHit[a.ID] = true
			}
		}
	}
	// Activity dependency edges propagate transitively (BFS).
	queue := []string{}
	for id := range actHit {
		queue = append(queue, id)
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, a := range newV.Activities {
			if !actHit[a.ID] && slices.Contains(a.DependsOn, cur) {
				actHit[a.ID] = true
				queue = append(queue, a.ID)
			}
		}
	}

	report := ImpactReport{Diff: d}
	for id := range objHit {
		report.AffectedObjectives = append(report.AffectedObjectives, id)
	}
	for id := range chHit {
		report.AffectedChapters = append(report.AffectedChapters, id)
	}
	for id := range actHit {
		report.AffectedActivities = append(report.AffectedActivities, id)
	}
	slices.Sort(report.AffectedObjectives)
	slices.Sort(report.AffectedChapters)
	slices.Sort(report.AffectedActivities)

	for _, p := range plans {
		scope := PlanScope{PlanID: p.ID, Title: p.Title}
		for _, aid := range p.ActivityIDs {
			item := PlanItem{ActivityID: aid, Action: ActionKeep, Reason: "未受影响，保留"}
			if actHit[aid] {
				if _, ok := newV.Activities[aid]; !ok {
					item.Action = ActionReplace
					item.Reason = "新版已移除该活动，需替换"
				} else {
					item.Action = ActionReorder
					item.Reason = "目标/章节/依赖已变化，需重排"
				}
			}
			scope.Items = append(scope.Items, item)
		}
		report.PlanScopes = append(report.PlanScopes, scope)
	}

	for _, s := range sessions {
		if s.Completed {
			report.PreservedClasses = append(report.PreservedClasses,
				fmt.Sprintf("%s (教案 %s, %s, 按当时目标 %v 解释)", s.ID, s.PlanID, s.HeldAt, s.ObjectiveSnapshot))
		}
	}
	slices.Sort(report.PreservedClasses)
	return report
}
