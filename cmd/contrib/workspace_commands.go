package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"contribution/internal/domain"
	"contribution/internal/graph"
	"contribution/internal/service"
)

func commandInit(path string, args []string) error {
	set := newFlagSet("init")
	id := set.String("id", "workspace", "workspace id")
	name := set.String("name", "", "workspace name")
	if err := set.Parse(args); err != nil {
		return err
	}
	if err := required(*name, "name"); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("workspace already exists: %s", path)
	}
	now := time.Now().UTC()
	workspace := service.NewWorkspace(*id, *name, now)
	if err := saveWorkspace(path, workspace); err != nil {
		return err
	}
	return printJSON(map[string]string{"workspace": *id, "file": path})
}

func commandMemberAdd(path string, args []string) error {
	set := newFlagSet("member-add")
	id := set.String("id", "", "member id")
	name := set.String("name", "", "member name")
	if err := set.Parse(args); err != nil {
		return err
	}
	if err := required(*id, "id"); err != nil {
		return err
	}
	if err := required(*name, "name"); err != nil {
		return err
	}
	workspace, err := loadWorkspace(path)
	if err != nil {
		return err
	}
	svc := service.New()
	if err := svc.AddMember(workspace, *id, *name); err != nil {
		return err
	}
	return saveWorkspace(path, workspace)
}

func commandTaskAdd(path string, args []string) error {
	set := newFlagSet("task-add")
	id := set.String("id", "", "task id")
	title := set.String("title", "", "task title")
	description := set.String("description", "", "task description")
	assignee := set.String("assignee", "", "assignee member id")
	participants := set.String("participants", "", "comma-separated member ids")
	status := set.String("status", string(domain.TaskOpen), "task status")
	if err := set.Parse(args); err != nil {
		return err
	}
	if err := required(*id, "id"); err != nil {
		return err
	}
	if err := required(*title, "title"); err != nil {
		return err
	}
	workspace, err := loadWorkspace(path)
	if err != nil {
		return err
	}
	task := domain.Task{
		ID:             *id,
		Title:          *title,
		Description:    *description,
		AssigneeID:     *assignee,
		ParticipantIDs: splitCSV(*participants),
		Status:         domain.TaskStatus(*status),
	}
	svc := service.New()
	if err := svc.AddTask(workspace, task); err != nil {
		return err
	}
	return saveWorkspace(path, workspace)
}

func commandRecalc(path string, args []string) error {
	set := newFlagSet("recalc")
	taskIDs := set.String("tasks", "", "comma-separated task ids")
	all := set.Bool("all", false, "recalculate every task")
	reason := set.String("reason", "manual_recalculation", "recalculation reason")
	if err := set.Parse(args); err != nil {
		return err
	}
	if !*all && strings.TrimSpace(*taskIDs) == "" {
		return errors.New("specify -tasks or -all")
	}
	workspace, err := loadWorkspace(path)
	if err != nil {
		return err
	}
	svc := service.New()
	if *all {
		if err := svc.RecalculateAll(workspace, *reason); err != nil {
			return err
		}
	} else {
		if _, err := svc.RecalculateTasks(workspace, splitCSV(*taskIDs), *reason); err != nil {
			return err
		}
	}
	return saveWorkspace(path, workspace)
}

func commandReport(path string, args []string) error {
	set := newFlagSet("report")
	if err := set.Parse(args); err != nil {
		return err
	}
	workspace, err := loadWorkspace(path)
	if err != nil {
		return err
	}
	report := graph.BuildReport(workspace, time.Now().UTC())
	return printJSON(report)
}

func commandGraph(path string, args []string) error {
	set := newFlagSet("graph")
	taskID := set.String("task", "", "task id; omit for all task graphs")
	if err := set.Parse(args); err != nil {
		return err
	}
	workspace, err := loadWorkspace(path)
	if err != nil {
		return err
	}
	if *taskID != "" {
		taskGraph, ok := workspace.Graph.Tasks[*taskID]
		if !ok {
			return fmt.Errorf("graph for task %q not found", *taskID)
		}
		return printJSON(taskGraph)
	}
	return printJSON(workspace.Graph)
}

func commandShow(path string, args []string) error {
	set := newFlagSet("show")
	if err := set.Parse(args); err != nil {
		return err
	}
	workspace, err := loadWorkspace(path)
	if err != nil {
		return err
	}
	return printJSON(workspace)
}

func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{}
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}
