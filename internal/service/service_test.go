package service_test

import (
	"path/filepath"
	"testing"
	"time"

	"contribution/internal/domain"
	"contribution/internal/graph"
	"contribution/internal/service"
	"contribution/internal/store"
)

func fixedService() *service.Service {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	return &service.Service{Now: func() time.Time {
		now = now.Add(time.Minute)
		return now
	}}
}

func baseWorkspace(t *testing.T, svc *service.Service) *domain.Workspace {
	t.Helper()
	workspace := service.NewWorkspace("ws-test", "test group", svc.Now())
	must(t, svc.AddMember(workspace, "m-heavy", "Heavy Committer"))
	must(t, svc.AddMember(workspace, "m-effective", "Effective Contributor"))
	return workspace
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func addTwoTasks(t *testing.T, svc *service.Service, workspace *domain.Workspace) {
	t.Helper()
	must(t, svc.AddTask(workspace, domain.Task{
		ID: "t-related", Title: "Related task", AssigneeID: "m-effective",
		ParticipantIDs: []string{"m-heavy", "m-effective"},
	}))
	must(t, svc.AddTask(workspace, domain.Task{
		ID: "t-unrelated", Title: "Unrelated task", AssigneeID: "m-effective",
		ParticipantIDs: []string{"m-effective"},
	}))
}

func TestReportUsesVerifiedEvidenceInsteadOfCommitCount(t *testing.T) {
	svc := fixedService()
	workspace := baseWorkspace(t, svc)
	addTwoTasks(t, svc, workspace)

	for index := 0; index < 12; index++ {
		must(t, svc.AddActivity(workspace, domain.Activity{
			ID:       "heavy-commit-" + string(rune('a'+index)),
			MemberID: "m-heavy", TaskID: "t-related",
			Kind: domain.ActivityCommit, Source: "local-mock", Anonymous: true,
		}))
	}
	must(t, svc.AddActivity(workspace, domain.Activity{
		ID: "effective-commit", MemberID: "m-effective", TaskID: "t-related",
		Kind: domain.ActivityCommit, Source: "manual",
	}))
	must(t, svc.AddActivity(workspace, domain.Activity{
		ID: "effective-comment", MemberID: "m-effective", TaskID: "t-related",
		Kind: domain.ActivityComment, Source: "manual",
	}))
	must(t, svc.AddActivity(workspace, domain.Activity{
		ID: "effective-meeting", MemberID: "m-effective", TaskID: "t-related",
		Kind: domain.ActivityMeeting, Source: "manual",
	}))
	must(t, svc.AddOutput(workspace, domain.OutputEvidence{
		ID: "heavy-output", MemberID: "m-heavy", TaskID: "t-related",
		Kind: domain.OutputCode, Title: "Small patch", Locator: "src/small.patch",
		Impact: 1, Status: domain.EvidenceVerified,
	}))
	must(t, svc.AddOutput(workspace, domain.OutputEvidence{
		ID: "effective-output", MemberID: "m-effective", TaskID: "t-related",
		Kind: domain.OutputDesign, Title: "Protocol design", Locator: "docs/protocol.md",
		Impact: 5, Status: domain.EvidenceVerified,
	}))

	report := graph.BuildReport(workspace, svc.Now())
	task := findTaskReport(t, report, "t-related")
	if len(task.Members) != 2 {
		t.Fatalf("members = %d, want 2", len(task.Members))
	}
	if task.Members[0].MemberID != "m-effective" {
		t.Fatalf("top member = %s, want m-effective", task.Members[0].MemberID)
	}
	if task.Members[0].VisibleActivity.Commits != 1 {
		t.Fatalf("effective commits = %d, want 1", task.Members[0].VisibleActivity.Commits)
	}
	if task.Members[0].ActualOutput.VerifiedImpact != 5 {
		t.Fatalf("effective impact = %d, want 5", task.Members[0].ActualOutput.VerifiedImpact)
	}
	if task.Members[1].VisibleActivity.Commits != 12 {
		t.Fatalf("heavy commits = %d, want 12", task.Members[1].VisibleActivity.Commits)
	}
	if task.Members[1].ActualOutput.VerifiedImpact != 1 {
		t.Fatalf("heavy impact = %d, want 1", task.Members[1].ActualOutput.VerifiedImpact)
	}
	if len(task.Members[0].Evidence) != 1 || len(task.Members[1].Evidence) != 1 {
		t.Fatal("report must retain the evidence list behind each actual-output summary")
	}
}

func TestAppealMaterialOnlyRecalculatesRelatedTaskAndPersists(t *testing.T) {
	svc := fixedService()
	workspace := baseWorkspace(t, svc)
	addTwoTasks(t, svc, workspace)
	must(t, svc.AddOutput(workspace, domain.OutputEvidence{
		ID: "base-output", MemberID: "m-effective", TaskID: "t-unrelated",
		Kind: domain.OutputCode, Title: "Base output", Locator: "src/base.go",
		Impact: 2, Status: domain.EvidenceVerified,
	}))

	unrelatedBefore := workspace.Graph.Tasks["t-unrelated"].Revision
	relatedBefore := workspace.Graph.Tasks["t-related"].Revision
	appeal, err := svc.CreateAppeal(workspace, "a-1", "m-heavy", "Missing evidence")
	must(t, err)
	material, affected, err := svc.AddAppealMaterial(workspace, appeal.ID, domain.AppealMaterial{
		TaskID: "t-related", Kind: domain.OutputDocument,
		Title: "Meeting decision record", Locator: "records/decision.md", Impact: 3,
	})
	must(t, err)
	if len(affected) != 1 || affected[0] != "t-related" {
		t.Fatalf("affected = %v, want [t-related]", affected)
	}
	if got := workspace.Graph.Tasks["t-related"].Revision; got != relatedBefore+1 {
		t.Fatalf("related revision = %d, want %d", got, relatedBefore+1)
	}
	if got := workspace.Graph.Tasks["t-unrelated"].Revision; got != unrelatedBefore {
		t.Fatalf("unrelated revision changed from %d to %d", unrelatedBefore, got)
	}
	if material.OutputEvidenceID == "" || material.Status != domain.EvidenceProposed {
		t.Fatalf("material mapping = %q/%q", material.OutputEvidenceID, material.Status)
	}

	graphBefore := workspace.Graph.Tasks["t-related"]
	if _, ok := graphNode(graphBefore, "output_evidence", material.OutputEvidenceID); !ok {
		t.Fatal("new material must be visible in the retained contribution graph")
	}
	path := filepath.Join(t.TempDir(), "workspace.json")
	must(t, store.Save(path, workspace))
	loaded, err := store.Load(path)
	must(t, err)
	if len(loaded.Appeals) != 1 || len(loaded.Appeals[0].Materials) != 1 {
		t.Fatal("appeal and material must survive JSON round trip")
	}
	if len(loaded.Graph.Tasks["t-related"].Edges) != len(graphBefore.Edges) {
		t.Fatal("contribution graph edges must survive JSON round trip")
	}
}

func TestAdjudicationKeepsOriginalGraphAndDecisionHistory(t *testing.T) {
	svc := fixedService()
	workspace := baseWorkspace(t, svc)
	addTwoTasks(t, svc, workspace)
	appeal, err := svc.CreateAppeal(workspace, "a-2", "m-heavy", "Unlinked artifact")
	must(t, err)
	material, _, err := svc.AddAppealMaterial(workspace, appeal.ID, domain.AppealMaterial{
		TaskID: "t-related", Kind: domain.OutputCode,
		Title: "Untracked patch", Locator: "src/untracked.patch", Impact: 4,
	})
	must(t, err)
	before := workspace.Graph.Tasks["t-related"]
	if _, ok := graphNode(before, "output_evidence", material.OutputEvidenceID); !ok {
		t.Fatal("proposed evidence missing before adjudication")
	}

	adjudication, err := svc.Adjudicate(workspace, service.AdjudicationRequest{
		ID: "adj-1", AppealID: appeal.ID, Reviewer: "reviewer",
		Notes: "Patch does not match the submitted statement.",
		Rulings: []domain.Ruling{{
			MaterialID: material.ID, Outcome: domain.EvidenceRejected,
			Impact: 4, Reason: "artifact belongs to a different task",
		}},
	})
	must(t, err)
	if adjudication.Decision != domain.AppealRejected {
		t.Fatalf("decision = %s, want rejected", adjudication.Decision)
	}
	original, ok := adjudication.OriginalGraphs["t-related"]
	if !ok {
		t.Fatal("original graph snapshot was not retained")
	}
	originalStatus := graphEvidenceStatus(t, original, material.OutputEvidenceID)
	if originalStatus != string(domain.EvidenceProposed) {
		t.Fatalf("original graph evidence status = %s, want proposed", originalStatus)
	}
	after := workspace.Graph.Tasks["t-related"]
	currentStatus := graphEvidenceStatus(t, after, material.OutputEvidenceID)
	if currentStatus != string(domain.EvidenceRejected) {
		t.Fatalf("current graph evidence status = %s, want rejected", currentStatus)
	}
	if _, ok := graphNode(after, "output_evidence", material.OutputEvidenceID); !ok {
		t.Fatal("adjudication must not remove rejected original evidence")
	}
	if len(after.Edges) < len(before.Edges) {
		t.Fatal("adjudication must not hide original graph edges")
	}
	if workspace.Appeals[0].Status != domain.AppealRejected {
		t.Fatal("appeal status must record the manual decision")
	}
}

func TestDepartingMemberOnlyRecalculatesRelatedTasks(t *testing.T) {
	svc := fixedService()
	workspace := service.NewWorkspace("ws-leave", "leave test", svc.Now())
	must(t, svc.AddMember(workspace, "m-leaving", "Leaving"))
	must(t, svc.AddMember(workspace, "m-other", "Other"))
	must(t, svc.AddTask(workspace, domain.Task{
		ID: "t-owned", Title: "Owned task", AssigneeID: "m-leaving",
		ParticipantIDs: []string{"m-leaving"},
	}))
	must(t, svc.AddTask(workspace, domain.Task{
		ID: "t-other", Title: "Other task", AssigneeID: "m-other",
		ParticipantIDs: []string{"m-other"},
	}))
	must(t, svc.AddTask(workspace, domain.Task{
		ID: "t-idle", Title: "Idle task",
	}))
	must(t, svc.AddOutput(workspace, domain.OutputEvidence{
		ID: "owned-output", MemberID: "m-leaving", TaskID: "t-owned",
		Kind: domain.OutputCode, Title: "Owned output", Locator: "src/owned.go",
		Impact: 3, Status: domain.EvidenceVerified,
	}))
	before := map[string]int{
		"t-owned": workspace.Graph.Tasks["t-owned"].Revision,
		"t-other": workspace.Graph.Tasks["t-other"].Revision,
		"t-idle":  workspace.Graph.Tasks["t-idle"].Revision,
	}

	affected, err := svc.LeaveMember(workspace, "m-leaving")
	must(t, err)
	if len(affected) != 1 || affected[0] != "t-owned" {
		t.Fatalf("affected = %v, want [t-owned]", affected)
	}
	if workspace.Graph.Tasks["t-other"].Revision != before["t-other"] {
		t.Fatal("unrelated task graph changed after departure")
	}
	if workspace.Graph.Tasks["t-idle"].Revision != before["t-idle"] {
		t.Fatal("idle task graph changed after departure")
	}
	if workspace.Graph.Tasks["t-owned"].Revision != before["t-owned"]+1 {
		t.Fatal("related task graph was not recalculated")
	}
	if workspace.Tasks[0].Status != domain.TaskNeedsReassignment {
		t.Fatalf("owned task status = %s, want needs_reassignment", workspace.Tasks[0].Status)
	}
	if workspace.Tasks[1].Status == domain.TaskNeedsReassignment {
		t.Fatal("unrelated task was reassigned")
	}
	ownedGraph := workspace.Graph.Tasks["t-owned"]
	if _, ok := graphEdge(ownedGraph, graph.EdgeMemberDeparted); !ok {
		t.Fatal("departure provenance edge missing")
	}
	if workspace.Members[0].Status != domain.MemberLeft || workspace.Members[0].LeftAt == nil {
		t.Fatal("member departure was not recorded")
	}
}

func findTaskReport(t *testing.T, report graph.Report, taskID string) graph.TaskReport {
	t.Helper()
	for _, task := range report.Tasks {
		if task.TaskID == taskID {
			return task
		}
	}
	t.Fatalf("report task %q not found", taskID)
	return graph.TaskReport{}
}

func graphNode(taskGraph domain.TaskGraph, kind, refID string) (domain.GraphNode, bool) {
	for _, node := range taskGraph.Nodes {
		if node.Kind == kind && node.RefID == refID {
			return node, true
		}
	}
	return domain.GraphNode{}, false
}

func graphEdge(taskGraph domain.TaskGraph, kind string) (domain.GraphEdge, bool) {
	for _, edge := range taskGraph.Edges {
		if edge.Kind == kind {
			return edge, true
		}
	}
	return domain.GraphEdge{}, false
}

func graphEvidenceStatus(t *testing.T, taskGraph domain.TaskGraph, evidenceID string) string {
	t.Helper()
	node, ok := graphNode(taskGraph, "output_evidence", evidenceID)
	if !ok {
		t.Fatalf("evidence node %q not found", evidenceID)
	}
	return node.Fields["status"]
}
