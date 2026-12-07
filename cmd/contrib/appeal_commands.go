package main

import (
	"fmt"

	"contribution/internal/domain"
	"contribution/internal/service"
)

func commandAppealCreate(path string, args []string) error {
	set := newFlagSet("appeal-create")
	id := set.String("id", "", "appeal id")
	memberID := set.String("member", "", "member id")
	statement := set.String("statement", "", "appeal statement")
	if err := set.Parse(args); err != nil {
		return err
	}
	if err := required(*id, "id"); err != nil {
		return err
	}
	if err := required(*memberID, "member"); err != nil {
		return err
	}
	if err := required(*statement, "statement"); err != nil {
		return err
	}
	workspace, err := loadWorkspace(path)
	if err != nil {
		return err
	}
	svc := service.New()
	appeal, err := svc.CreateAppeal(workspace, *id, *memberID, *statement)
	if err != nil {
		return err
	}
	if err := saveWorkspace(path, workspace); err != nil {
		return err
	}
	return printJSON(appeal)
}

func commandAppealMaterial(path string, args []string) error {
	set := newFlagSet("appeal-material")
	appealID := set.String("appeal", "", "appeal id")
	id := set.String("id", "", "material id; generated when omitted")
	taskID := set.String("task", "", "task id")
	kind := set.String("kind", string(domain.OutputDocument), "output kind")
	title := set.String("title", "", "material title")
	locator := set.String("locator", "", "artifact path or URL")
	description := set.String("description", "", "material description")
	impact := set.Int("impact", 1, "impact from 1 to 5")
	if err := set.Parse(args); err != nil {
		return err
	}
	for name, value := range map[string]string{
		"appeal": *appealID, "task": *taskID, "title": *title, "locator": *locator,
	} {
		if err := required(value, name); err != nil {
			return err
		}
	}
	workspace, err := loadWorkspace(path)
	if err != nil {
		return err
	}
	material := domain.AppealMaterial{
		ID: *id, TaskID: *taskID, Kind: domain.OutputKind(*kind),
		Title: *title, Locator: *locator, Description: *description, Impact: *impact,
	}
	svc := service.New()
	added, affected, err := svc.AddAppealMaterial(workspace, *appealID, material)
	if err != nil {
		return err
	}
	if err := saveWorkspace(path, workspace); err != nil {
		return err
	}
	return printJSON(map[string]any{
		"material":           added,
		"recalculated_tasks": affected,
	})
}

func commandAdjudicate(path string, args []string) error {
	set := newFlagSet("adjudicate")
	input := set.String("input", "-", "JSON request path, or - for stdin")
	if err := set.Parse(args); err != nil {
		return err
	}
	if err := required(*input, "input"); err != nil {
		return err
	}
	var request service.AdjudicationRequest
	if err := readJSONInput(*input, &request); err != nil {
		return fmt.Errorf("read adjudication request: %w", err)
	}
	workspace, err := loadWorkspace(path)
	if err != nil {
		return err
	}
	svc := service.New()
	adjudication, err := svc.Adjudicate(workspace, request)
	if err != nil {
		return err
	}
	if err := saveWorkspace(path, workspace); err != nil {
		return err
	}
	return printJSON(adjudication)
}

func commandMemberLeave(path string, args []string) error {
	set := newFlagSet("member-leave")
	id := set.String("id", "", "member id")
	if err := set.Parse(args); err != nil {
		return err
	}
	if err := required(*id, "id"); err != nil {
		return err
	}
	workspace, err := loadWorkspace(path)
	if err != nil {
		return err
	}
	svc := service.New()
	affected, err := svc.LeaveMember(workspace, *id)
	if err != nil {
		return err
	}
	if err := saveWorkspace(path, workspace); err != nil {
		return err
	}
	return printJSON(map[string]any{
		"member_id":        *id,
		"affected_tasks":   affected,
		"unrelated_graphs": "unchanged",
	})
}
