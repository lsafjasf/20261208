package main

import (
	"fmt"
)

// migratePlan replaces activities marked "replace" in the plan scope.
// Before each replacement it checks assigned materials and learning tasks
// and migrates every legacy reference item by item into the store.
// Completed classes are never modified.
func migratePlan(scope PlanScope, oldV, newV CurriculumVersion, materials []Material, tasks []LearningTask, sessions []ClassSession, st *Store) ([]Material, []LearningTask, []string, error) {
	log := []string{}
	replacement := map[string]string{}
	for _, item := range scope.Items {
		if item.Action != ActionReplace {
			continue
		}
		to, err := pickReplacement(item.ActivityID, oldV, newV)
		if err != nil {
			return materials, tasks, log, err
		}
		replacement[item.ActivityID] = to
	}
	for _, s := range sessions {
		if s.PlanID == scope.PlanID && s.Completed {
			log = append(log, fmt.Sprintf("课堂 %s 已完成，保持原记录，不迁移", s.ID))
		}
	}
	for from, to := range replacement {
		for i, m := range materials {
			if m.ActivityID == from {
				materials[i].ActivityID = to
				st.Migrations = append(st.Migrations, Migration{
					PlanID: scope.PlanID, RefKind: "material", RefID: m.ID,
					FromActID: from, ToActID: to, Migrated: nowISO(),
				})
				log = append(log, fmt.Sprintf("材料 %s(%s): %s -> %s", m.ID, m.Title, from, to))
			}
		}
		for i, t := range tasks {
			if t.ActivityID == from {
				tasks[i].ActivityID = to
				st.Migrations = append(st.Migrations, Migration{
					PlanID: scope.PlanID, RefKind: "task", RefID: t.ID,
					FromActID: from, ToActID: to, Migrated: nowISO(),
				})
				log = append(log, fmt.Sprintf("学习任务 %s(%s): %s -> %s", t.ID, t.Title, from, to))
			}
		}
	}
	if len(replacement) == 0 {
		log = append(log, "教案 "+scope.PlanID+" 无需替换活动")
	}
	return materials, tasks, log, nil
}

// pickReplacement finds the new-version activity in the same chapter that
// covers at least one objective of the removed activity.
func pickReplacement(removedID string, oldV, newV CurriculumVersion) (string, error) {
	old, ok := oldV.Activities[removedID]
	if !ok {
		return "", fmt.Errorf("活动 %s 不在旧版 %s 中", removedID, oldV.ID)
	}
	for _, a := range newV.Activities {
		if a.ChapterID != old.ChapterID {
			continue
		}
		for _, oid := range a.ObjectiveIDs {
			for _, oldOID := range old.ObjectiveIDs {
				if oid == oldOID {
					return a.ID, nil
				}
			}
		}
	}
	return "", fmt.Errorf("活动 %s 在新版 %s 中无替代", removedID, newV.ID)
}
