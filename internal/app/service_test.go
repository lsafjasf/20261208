package app_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"policyreview/internal/app"
	"policyreview/internal/mock"
	"policyreview/internal/model"
	"policyreview/internal/review"
)

var scenarioStart = time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)

func TestSupplementReopensOnlyTargetControl(t *testing.T) {
	service := newService()
	review.RunScan(service.Workspace, scenarioStart)
	before := controlsJSON(service.Workspace)

	result, err := service.Supplement(app.SupplementRequest{
		ControlID:       "CTL-002",
		AttachmentID:    "ATT-002B",
		Actor:           "owner",
		ActorRole:       "policy_owner",
		At:              scenarioStart.Add(2 * time.Minute),
		ExpiresAt:       day(2027, 6, 30),
		CoveredElements: []string{"deletion_process", "audit_log"},
		Note:            "replacement evidence",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Reopened || len(result.AffectedControlIDs) != 1 || result.AffectedControlIDs[0] != "CTL-002" {
		t.Fatalf("supplement scope = reopened:%t affected:%v", result.Reopened, result.AffectedControlIDs)
	}
	after := controlsJSON(service.Workspace)
	assertOnlyChanged(t, before, after, "CTL-002")

	control := service.Workspace.Control("CTL-002")
	if control.Outcome != model.OutcomePassed {
		t.Fatalf("CTL-002 outcome = %s, want passed", control.Outcome)
	}
	if control.Issue == nil || control.Issue.Status != model.IssueClosed {
		t.Fatalf("CTL-002 issue was not closed after valid supplement")
	}
	if len(service.Supplementals.Results) != 1 {
		t.Fatalf("supplemental results = %d, want 1", len(service.Supplementals.Results))
	}
}

func TestSuccessfulAppealChangesOnlyTargetJudgmentAndDeadline(t *testing.T) {
	service := newService()
	review.RunScan(service.Workspace, scenarioStart)
	before := controlsJSON(service.Workspace)

	appeal, err := service.FileAppeal(app.AppealRequest{
		ControlID:         "CTL-005",
		Actor:             "owner",
		ActorRole:         "control_owner",
		Reason:            "attachment content was confirmed against the current control version",
		At:                scenarioStart.Add(3 * time.Minute),
		RequestedOutcome:  model.OutcomePassed,
		RequestedDeadline: day(2027, 1, 15),
	})
	if err != nil {
		t.Fatal(err)
	}
	if appeal.Status != model.AppealPending {
		t.Fatalf("filing an appeal changed its status to %s", appeal.Status)
	}
	decided, err := service.Decide(app.DecisionRequest{
		AppealID:  appeal.ID,
		Actor:     "manager",
		ActorRole: "compliance_manager",
		Granted:   true,
		Note:      "item-level justification accepted",
		At:        scenarioStart.Add(4 * time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	if decided.Status != model.AppealGranted {
		t.Fatalf("decided appeal status = %s", decided.Status)
	}
	if service.Workspace.Appeals[0].Status != model.AppealGranted {
		t.Fatalf("appeal decision was not persisted in the workspace")
	}
	after := controlsJSON(service.Workspace)
	assertOnlyChanged(t, before, after, "CTL-005")

	control := service.Workspace.Control("CTL-005")
	if control.Outcome != model.OutcomePassed {
		t.Fatalf("CTL-005 outcome = %s, want passed", control.Outcome)
	}
	if control.SupplementDeadline == nil || !control.SupplementDeadline.Equal(*day(2027, 1, 15)) {
		t.Fatalf("CTL-005 deadline was not changed to the requested value")
	}
	if service.Workspace.Control("CTL-003").Outcome != model.OutcomeInsufficientExplanation ||
		service.Workspace.Control("CTL-004").Outcome != model.OutcomeMissing {
		t.Fatalf("unrelated control outcomes changed during appeal")
	}
}

func TestAppealRejectsUnauthorizedRole(t *testing.T) {
	service := newService()
	review.RunScan(service.Workspace, scenarioStart)
	_, err := service.FileAppeal(app.AppealRequest{
		ControlID:        "CTL-004",
		Actor:            "intruder",
		ActorRole:        "viewer",
		Reason:           "not authorized",
		At:               scenarioStart,
		RequestedOutcome: model.OutcomePassed,
	})
	if !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("error = %v, want ErrForbidden", err)
	}
	if len(service.Workspace.Appeals) != 0 {
		t.Fatalf("unauthorized appeal was stored")
	}
}

func TestSupplementRejectsVersionMismatchedAttachment(t *testing.T) {
	service := newService()
	review.RunScan(service.Workspace, scenarioStart)
	before := controlsJSON(service.Workspace)
	result, err := service.Supplement(app.SupplementRequest{
		ControlID:       "CTL-005",
		AttachmentID:    "ATT-005",
		Actor:           "owner",
		ActorRole:       "policy_owner",
		At:              scenarioStart.Add(time.Minute),
		CoveredElements: []string{"exception_scope", "audit_log"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Result != "rejected" || len(result.AffectedControlIDs) != 0 {
		t.Fatalf("mismatched supplement result = %s, affected=%v", result.Result, result.AffectedControlIDs)
	}
	assertNoChanges(t, before, controlsJSON(service.Workspace))
	if len(service.Supplementals.Results) != 1 {
		t.Fatalf("rejected supplemental result was not stored")
	}
}

func TestClosedTargetStaysClosedAfterRescan(t *testing.T) {
	service := newService()
	review.RunScan(service.Workspace, scenarioStart)
	_, err := service.Supplement(app.SupplementRequest{
		ControlID:       "CTL-002",
		AttachmentID:    "ATT-002B",
		Actor:           "owner",
		ActorRole:       "policy_owner",
		At:              scenarioStart.Add(time.Minute),
		ExpiresAt:       day(2027, 6, 30),
		CoveredElements: []string{"deletion_process", "audit_log"},
	})
	if err != nil {
		t.Fatal(err)
	}
	scan := review.RunScan(service.Workspace, scenarioStart.Add(2*time.Minute))
	if scan.Scan.NewIssues != 0 {
		t.Fatalf("rescan counted %d new issues after closure", scan.Scan.NewIssues)
	}
	control := service.Workspace.Control("CTL-002")
	if control.Outcome != model.OutcomePassed || control.Issue.Status != model.IssueClosed {
		t.Fatalf("closed CTL-002 was reopened: outcome=%s issue=%s", control.Outcome, control.Issue.Status)
	}
}

func newService() *app.Service {
	bundle := mock.NewBundle()
	return &app.Service{
		Workspace:     bundle.Workspace,
		Permissions:   bundle.Permissions,
		Supplementals: bundle.Supplementals,
	}
}

func controlsJSON(workspace *model.Workspace) map[string]string {
	result := map[string]string{}
	for _, control := range workspace.Controls {
		data, _ := json.Marshal(control)
		result[control.ID] = string(data)
	}
	return result
}

func assertOnlyChanged(t *testing.T, before, after map[string]string, wanted string) {
	t.Helper()
	changed := []string{}
	for id := range after {
		if before[id] != after[id] {
			changed = append(changed, id)
		}
	}
	if len(changed) != 1 || changed[0] != wanted {
		t.Fatalf("changed controls = %v, want only %s", changed, wanted)
	}
}

func assertNoChanges(t *testing.T, before, after map[string]string) {
	t.Helper()
	for id := range after {
		if before[id] != after[id] {
			t.Fatalf("control %s changed unexpectedly", id)
		}
	}
}

func day(year int, month time.Month, dayOfMonth int) *time.Time {
	value := time.Date(year, month, dayOfMonth, 0, 0, 0, 0, time.UTC)
	return &value
}
