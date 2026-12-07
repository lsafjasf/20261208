package main

import (
	"fmt"
	"time"

	"contribution/internal/domain"
	"contribution/internal/mockdata"
	"contribution/internal/service"
)

func commandActivityAdd(path string, args []string) error {
	set := newFlagSet("activity-add")
	id := set.String("id", "", "activity id")
	memberID := set.String("member", "", "member id")
	taskID := set.String("task", "", "task id")
	kind := set.String("kind", string(domain.ActivityCommit), "commit, comment, or meeting")
	summary := set.String("summary", "", "activity summary")
	source := set.String("source", "manual", "record source")
	anonymous := set.Bool("anonymous", false, "mark the record anonymous")
	alias := set.String("alias", "", "anonymous display alias")
	at := set.String("at", "", "RFC3339 timestamp")
	if err := set.Parse(args); err != nil {
		return err
	}
	if err := required(*id, "id"); err != nil {
		return err
	}
	if err := required(*memberID, "member"); err != nil {
		return err
	}
	if err := required(*taskID, "task"); err != nil {
		return err
	}
	workspace, err := loadWorkspace(path)
	if err != nil {
		return err
	}
	activity := domain.Activity{
		ID: *id, MemberID: *memberID, TaskID: *taskID,
		Kind: domain.ActivityKind(*kind), Summary: *summary,
		Source: *source, Anonymous: *anonymous, AnonymousAs: *alias,
	}
	if *at != "" {
		parsed, err := time.Parse(time.RFC3339, *at)
		if err != nil {
			return fmt.Errorf("parse -at: %w", err)
		}
		activity.OccurredAt = parsed
	}
	svc := service.New()
	if err := svc.AddActivity(workspace, activity); err != nil {
		return err
	}
	return saveWorkspace(path, workspace)
}

func commandOutputAdd(path string, args []string) error {
	set := newFlagSet("output-add")
	id := set.String("id", "", "output evidence id")
	memberID := set.String("member", "", "member id")
	taskID := set.String("task", "", "task id")
	kind := set.String("kind", string(domain.OutputCode), "output kind")
	title := set.String("title", "", "output title")
	locator := set.String("locator", "", "artifact path or URL")
	description := set.String("description", "", "output description")
	impact := set.Int("impact", 1, "verified impact from 1 to 5")
	status := set.String("status", string(domain.EvidenceProposed), "proposed or verified")
	origin := set.String("origin", "manual", "evidence origin")
	if err := set.Parse(args); err != nil {
		return err
	}
	for name, value := range map[string]string{
		"id": *id, "member": *memberID, "task": *taskID,
		"title": *title, "locator": *locator,
	} {
		if err := required(value, name); err != nil {
			return err
		}
	}
	workspace, err := loadWorkspace(path)
	if err != nil {
		return err
	}
	output := domain.OutputEvidence{
		ID: *id, MemberID: *memberID, TaskID: *taskID,
		Kind: domain.OutputKind(*kind), Title: *title, Locator: *locator,
		Description: *description, Impact: *impact,
		Status: domain.EvidenceStatus(*status), Origin: *origin,
	}
	svc := service.New()
	if err := svc.AddOutput(workspace, output); err != nil {
		return err
	}
	return saveWorkspace(path, workspace)
}

func commandMockActivity(path string, args []string) error {
	set := newFlagSet("mock-activity")
	input := set.String("input", "", "JSON file containing mockdata.ActivityPlan array")
	seed := set.Int64("seed", 1, "deterministic local seed")
	startText := set.String("start", "", "RFC3339 start time; defaults to now")
	if err := set.Parse(args); err != nil {
		return err
	}
	if err := required(*input, "input"); err != nil {
		return err
	}
	var plans []mockdata.ActivityPlan
	if err := readJSONInput(*input, &plans); err != nil {
		return fmt.Errorf("read mock plans: %w", err)
	}
	start := time.Now().UTC()
	if *startText != "" {
		parsed, err := time.Parse(time.RFC3339, *startText)
		if err != nil {
			return fmt.Errorf("parse -start: %w", err)
		}
		start = parsed
	}
	activities := mockdata.GenerateActivities(*seed, start, plans)
	workspace, err := loadWorkspace(path)
	if err != nil {
		return err
	}
	svc := service.New()
	for _, activity := range activities {
		if err := svc.AddActivity(workspace, activity); err != nil {
			return fmt.Errorf("add %s: %w", activity.ID, err)
		}
	}
	if err := saveWorkspace(path, workspace); err != nil {
		return err
	}
	return printJSON(map[string]any{
		"generated": len(activities),
		"source":    "local-mock",
		"seed":      *seed,
	})
}
