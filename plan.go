package main

import (
	"fmt"
	"strings"
)

// BuildPlan compares schema versions against the running task dependencies and
// classifies every structural change into automatic / blocking / watch / no-impact.
func BuildPlan(sc *Scenario) Plan {
	plan := Plan{}
	taskByID := make(map[string]TaskSpec, len(sc.Tasks))
	referencedTask := make(map[string]bool)
	for _, task := range sc.Tasks {
		taskByID[task.ID] = task
	}
	for _, ch := range sc.Changes {
		for _, dep := range ch.Deps {
			referencedTask[dep.TaskID] = true
		}
	}

	comparison := VersionComparison{SchemaID: sc.SchemaID, OldVersion: sc.OldVersion, NewVersion: sc.NewVersion}
	for _, task := range sc.Tasks {
		view := TaskView{
			TaskID:           task.ID,
			TaskName:         task.Name,
			Status:           task.Status,
			PinnedVersion:    task.PinnedVersion,
			OldSchemaVersion: sc.OldVersion,
			NewSchemaVersion: sc.NewVersion,
			Active:           task.Status == "running" || task.Status == "queued",
			Running:          task.Status == "running",
		}
		if task.PinnedVersion == sc.NewVersion {
			view.VersionState = "current"
		} else {
			view.VersionState = "stale"
		}
		view.ReferencesChangedField = referencedTask[task.ID]
		comparison.Tasks = append(comparison.Tasks, view)
	}
	plan.VersionComparison = comparison

	for i := range sc.Changes {
		ch := &sc.Changes[i]
		mapping := buildMapping(sc, taskByID, ch)
		plan.Mappings = append(plan.Mappings, mapping)
		switch mapping.Bucket {
		case BucketAuto:
			plan.AutoMigratable = append(plan.AutoMigratable, mapping)
		case BucketBlockers:
			plan.Blockers = append(plan.Blockers, mapping)
		case BucketWatch:
			plan.Watchlist = append(plan.Watchlist, mapping)
		case BucketNoImpact:
			plan.NoImpact = append(plan.NoImpact, mapping)
		}
	}

	plan.Summary = buildSummary(sc, plan)
	return plan
}

func buildMapping(sc *Scenario, taskByID map[string]TaskSpec, ch *ChangeSpec) *Mapping {
	m := &Mapping{
		MappingID:     ch.ID,
		LogicalKey:    ch.LogicalKey,
		ChangeKind:    ch.ChangeKind,
		MappingMode:   ch.MappingMode,
		Transform:     ch.Transform,
		OldField:      ch.Old,
		NewField:      ch.New,
		AffectedTasks: []AffectedTask{},
		Reasons:       []string{},
	}

	for _, dep := range ch.Deps {
		task, ok := taskByID[dep.TaskID]
		if !ok {
			continue
		}
		riskOpen, action := taskAction(sc, task)
		m.AffectedTasks = append(m.AffectedTasks, AffectedTask{
			TaskID:        task.ID,
			TaskName:      task.Name,
			Status:        task.Status,
			PinnedVersion: task.PinnedVersion,
			Reference:     dep.Reference,
			Usage:         dep.Usage,
			Active:        task.Status == "running" || task.Status == "queued",
			Running:       task.Status == "running",
			RiskOpen:      riskOpen,
			Action:        action,
		})
	}

	for _, at := range m.AffectedTasks {
		if at.Running && at.PinnedVersion == sc.OldVersion {
			m.RequiresRunningTaskRestart = true
			break
		}
	}

	if ch.New != nil && ch.ValueField != "" && ch.Old != nil {
		m.Containment = checkContainment(ch.Old.Type, ch.New.Type, ch.ValueField, sc.Records.Rows)
	}

	switch ch.ChangeKind {
	case "added":
		m.Decision = DecisionAuto
		m.Bucket = BucketAuto
		m.AutoMigratable = true
		m.Reasons = []string{"新增字段为可选；迁移不注入默认值，旧记录保持字段缺席"}

	case "deleted":
		activeIDs := []string{}
		terminalIDs := []string{}
		for _, at := range m.AffectedTasks {
			if at.Active {
				activeIDs = append(activeIDs, at.TaskID)
			} else {
				terminalIDs = append(terminalIDs, at.TaskID)
			}
		}
		if len(activeIDs) > 0 {
			m.Decision = DecisionBlocked
			m.Bucket = BucketBlockers
			m.Reasons = []string{"删除影响仍在运行或排队的下游契约"}
			m.Blockers = []string{fmt.Sprintf("字段已删除，但 %d 个旧版活跃任务仍依赖它（%s）",
				len(activeIDs), strings.Join(activeIDs, ","))}
		} else {
			m.Decision = DecisionNoImpact
			m.Bucket = BucketNoImpact
			m.Reasons = []string{fmt.Sprintf("删除仅被终态任务引用（%s）；不阻断当前运行，但保留历史映射和回滚依据",
				strings.Join(terminalIDs, ","))}
		}

	case "rename", "type_change":
		switch m.Containment.Verdict {
		case VerdictIncompatible:
			m.Decision = DecisionBlocked
			m.Bucket = BucketBlockers
			m.Reasons = []string{"新类型不能容纳全部已观测旧值"}
			m.Blockers = append([]string{m.Containment.Reason}, mismatchBlockerLines(m.Containment)...)
			if m.RequiresRunningTaskRestart {
				m.Reasons = append(m.Reasons, restartReason)
			}
		case VerdictUndetermined:
			m.Decision = DecisionWatch
			m.Bucket = BucketWatch
			m.WatchReasons = []string{m.Containment.Reason}
			m.Reasons = []string{"容纳性无法证明；进入观察名单，不使用默认值或抽样通过"}
			if m.RequiresRunningTaskRestart {
				m.Reasons = append(m.Reasons, restartReason)
			}
		case VerdictCompatible:
			m.Decision = DecisionAuto
			m.Bucket = BucketAuto
			m.AutoMigratable = true
			m.Reasons = []string{m.Containment.Reason}
			if ch.ChangeKind == "rename" {
				m.Reasons = append(m.Reasons, "稳定 logicalKey 一致，可按物理改名映射")
			}
			if m.RequiresRunningTaskRestart {
				m.Reasons = append(m.Reasons, restartReason)
			}
		}
	}

	return m
}

// taskAction derives the per-task risk action from its lifecycle state and
// pinned schema version.
func taskAction(sc *Scenario, task TaskSpec) (bool, string) {
	switch {
	case task.Status == "succeeded" || task.Status == "failed":
		return false, "任务已成功结束；依赖仅作为历史证据和回滚依据保留"
	case task.Status == "queued":
		return true, "排队任务应在阻断项解除或映射确认后再启动"
	case task.PinnedVersion == sc.NewVersion:
		return true, "运行中任务已位于新版本；迁移后校验其读取结果"
	default:
		return true, actionStaleRunning
	}
}

func buildSummary(sc *Scenario, plan Plan) Summary {
	s := Summary{
		TotalStructuralMappings: len(plan.Mappings),
		ChangedFields:           len(plan.Mappings),
		AutoMigratable:          len(plan.AutoMigratable),
		Blockers:                len(plan.Blockers),
		Watchlist:               len(plan.Watchlist),
		NoImpact:                len(plan.NoImpact),
		FullMigrationAllowed:    len(plan.Blockers) == 0 && len(plan.Watchlist) == 0,
		AutomaticSubsetAllowed:  len(plan.AutoMigratable) > 0,
	}
	for _, task := range plan.VersionComparison.Tasks {
		if task.Running {
			s.RunningTasks++
		}
		if task.Active {
			s.ActiveTasks++
		}
		if task.Running && task.ReferencesChangedField {
			s.RunningAffectedTasks++
		}
	}

	staleRunning := false
	for _, task := range plan.VersionComparison.Tasks {
		if task.Running && task.VersionState == "stale" {
			staleRunning = true
			break
		}
	}
	unresolved := s.Blockers + s.Watchlist
	s.OpenStructuralRisk = staleRunning || unresolved > 0
	if s.OpenStructuralRisk {
		s.RiskMessage = fmt.Sprintf("仍有运行中任务绑定旧版 %s；%d 个变更字段存在阻断或观察项，结构风险未解除",
			sc.OldVersion, unresolved)
	} else {
		s.RiskMessage = "Schema 版本与任务依赖比对完成：全部变更可自动迁移，且无运行中任务绑定旧版本"
	}
	return s
}
