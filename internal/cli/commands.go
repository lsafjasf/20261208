package cli

import (
	"fmt"
	"io"

	"policyreview/internal/app"
	"policyreview/internal/model"
	"policyreview/internal/store"
)

func runSupplement(args []string, stdout io.Writer) error {
	flags := newFlags("supplement")
	dir := flags.string("dir", "artifacts", "workspace directory")
	controlID := flags.string("control", "", "target control ID")
	attachmentID := flags.string("attachment", "", "attachment ID")
	actor := flags.string("actor", "", "submitter name")
	role := flags.string("role", "", "submitter role")
	covered := flags.string("covered", "", "comma-separated covered elements")
	expires := flags.string("expires", "", "evidence expiry YYYY-MM-DD")
	note := flags.string("note", "", "supplement note")
	nowText := flags.string("now", "", "submission time (RFC3339)")
	if err := flags.parse(args); err != nil {
		return err
	}
	if *controlID == "" || *attachmentID == "" || *actor == "" || *role == "" {
		return fmt.Errorf("-control, -attachment, -actor and -role are required")
	}
	now, err := scanTime(*nowText)
	if err != nil {
		return err
	}
	expiry, err := parseDay(*expires)
	if err != nil {
		return err
	}
	destination := store.New(*dir)
	bundle, err := destination.Load()
	if err != nil {
		return err
	}
	service := &app.Service{Workspace: bundle.Workspace, Permissions: bundle.Permissions, Supplementals: bundle.Supplementals}
	result, err := service.Supplement(app.SupplementRequest{
		ControlID:       *controlID,
		AttachmentID:    *attachmentID,
		Actor:           *actor,
		ActorRole:       *role,
		At:              now,
		ExpiresAt:       expiry,
		CoveredElements: splitList(*covered),
		Note:            *note,
	})
	if err != nil {
		return err
	}
	if err := destination.Save(bundle); err != nil {
		return err
	}
	return printJSON(stdout, result)
}

func runAppeal(args []string, stdout io.Writer) error {
	flags := newFlags("appeal")
	dir := flags.string("dir", "artifacts", "workspace directory")
	controlID := flags.string("control", "", "target control ID")
	actor := flags.string("actor", "", "submitter name")
	role := flags.string("role", "", "submitter role")
	reason := flags.string("reason", "", "item-level appeal reason")
	outcomeText := flags.string("outcome", "passed", "requested outcome")
	deadlineText := flags.string("deadline", "", "requested supplement deadline YYYY-MM-DD")
	nowText := flags.string("now", "", "submission time (RFC3339)")
	if err := flags.parse(args); err != nil {
		return err
	}
	if *controlID == "" || *actor == "" || *role == "" || *reason == "" {
		return fmt.Errorf("-control, -actor, -role and -reason are required")
	}
	now, err := scanTime(*nowText)
	if err != nil {
		return err
	}
	deadline, err := parseDay(*deadlineText)
	if err != nil {
		return err
	}
	requested := model.Outcome(*outcomeText)
	if !requested.Valid() {
		return fmt.Errorf("invalid -outcome %q", *outcomeText)
	}
	destination := store.New(*dir)
	bundle, err := destination.Load()
	if err != nil {
		return err
	}
	service := &app.Service{Workspace: bundle.Workspace, Permissions: bundle.Permissions, Supplementals: bundle.Supplementals}
	appeal, err := service.FileAppeal(app.AppealRequest{
		ControlID:         *controlID,
		Actor:             *actor,
		ActorRole:         *role,
		Reason:            *reason,
		At:                now,
		RequestedOutcome:  requested,
		RequestedDeadline: deadline,
	})
	if err != nil {
		return err
	}
	if err := destination.Save(bundle); err != nil {
		return err
	}
	return printJSON(stdout, appeal)
}

func runDecide(args []string, stdout io.Writer) error {
	flags := newFlags("decide")
	dir := flags.string("dir", "artifacts", "workspace directory")
	appealID := flags.string("appeal", "", "appeal ID")
	actor := flags.string("actor", "", "decider name")
	role := flags.string("role", "", "decider role")
	grant := flags.bool("grant", false, "grant the appeal")
	note := flags.string("note", "", "decision note")
	nowText := flags.string("now", "", "decision time (RFC3339)")
	if err := flags.parse(args); err != nil {
		return err
	}
	if *appealID == "" || *actor == "" || *role == "" {
		return fmt.Errorf("-appeal, -actor and -role are required")
	}
	now, err := scanTime(*nowText)
	if err != nil {
		return err
	}
	destination := store.New(*dir)
	bundle, err := destination.Load()
	if err != nil {
		return err
	}
	service := &app.Service{Workspace: bundle.Workspace, Permissions: bundle.Permissions, Supplementals: bundle.Supplementals}
	appeal, err := service.Decide(app.DecisionRequest{
		AppealID:  *appealID,
		Actor:     *actor,
		ActorRole: *role,
		Granted:   *grant,
		Note:      *note,
		At:        now,
	})
	if err != nil {
		return err
	}
	if err := destination.Save(bundle); err != nil {
		return err
	}
	return printJSON(stdout, appeal)
}
