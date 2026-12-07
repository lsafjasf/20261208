package main

import (
	"fmt"
	"slices"
)

// VersionDiff is the replayed difference between two curriculum versions.
type VersionDiff struct {
	FromVersion       string   `json:"fromVersion"`
	ToVersion         string   `json:"toVersion"`
	ChangedObjectives []string `json:"changedObjectives"`
	AddedObjectives   []string `json:"addedObjectives"`
	RemovedObjectives []string `json:"removedObjectives"`
	ChangedChapters   []string `json:"changedChapters"`
	ChangedActivities []string `json:"changedActivities"`
	RemovedActivities []string `json:"removedActivities"`
}

func sameStrings(a, b []string) bool {
	as := slices.Clone(a)
	bs := slices.Clone(b)
	slices.Sort(as)
	slices.Sort(bs)
	return slices.Equal(as, bs)
}

// replayDiff computes the diff by replaying the two local mock versions.
func replayDiff(oldV, newV CurriculumVersion) VersionDiff {
	d := VersionDiff{FromVersion: oldV.ID, ToVersion: newV.ID}
	for id, no := range newV.Objectives {
		oo, ok := oldV.Objectives[id]
		if !ok {
			d.AddedObjectives = append(d.AddedObjectives, id)
			continue
		}
		if oo.Title != no.Title || !sameStrings(oo.Prereqs, no.Prereqs) {
			d.ChangedObjectives = append(d.ChangedObjectives, id)
		}
	}
	for id := range oldV.Objectives {
		if _, ok := newV.Objectives[id]; !ok {
			d.RemovedObjectives = append(d.RemovedObjectives, id)
		}
	}
	for id, nc := range newV.Chapters {
		oc, ok := oldV.Chapters[id]
		if !ok || oc.Title != nc.Title || !sameStrings(oc.ObjectiveIDs, nc.ObjectiveIDs) {
			d.ChangedChapters = append(d.ChangedChapters, id)
		}
	}
	for id, na := range newV.Activities {
		oa, ok := oldV.Activities[id]
		if !ok || oa.Title != na.Title || oa.ChapterID != na.ChapterID ||
			!sameStrings(oa.ObjectiveIDs, na.ObjectiveIDs) || !sameStrings(oa.DependsOn, na.DependsOn) {
			d.ChangedActivities = append(d.ChangedActivities, id)
		}
	}
	for id := range oldV.Activities {
		if _, ok := newV.Activities[id]; !ok {
			d.RemovedActivities = append(d.RemovedActivities, id)
		}
	}
	slices.Sort(d.ChangedObjectives)
	slices.Sort(d.AddedObjectives)
	slices.Sort(d.RemovedObjectives)
	slices.Sort(d.ChangedChapters)
	slices.Sort(d.ChangedActivities)
	slices.Sort(d.RemovedActivities)
	return d
}

func (d VersionDiff) String() string {
	return fmt.Sprintf("版本差异 %s -> %s: 变更目标=%v 新增目标=%v 移除目标=%v 变更章节=%v 变更活动=%v 移除活动=%v",
		d.FromVersion, d.ToVersion, d.ChangedObjectives, d.AddedObjectives,
		d.RemovedObjectives, d.ChangedChapters, d.ChangedActivities, d.RemovedActivities)
}
