package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"contribution/internal/domain"
	"contribution/internal/graph"
	"contribution/internal/mockdata"
	"contribution/internal/service"
	"contribution/internal/store"
)

func main() {
	workspacePath := "data/project.json"
	reportPath := "data/report.json"
	if len(os.Args) > 1 {
		workspacePath = os.Args[1]
	}

	clock := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	svc := service.New()
	svc.Now = func() time.Time {
		clock = clock.Add(time.Minute)
		return clock
	}

	workspace := service.NewWorkspace("demo-group", "Group Project Contribution Evidence", clock)
	must(svc.AddMember(workspace, "m-alice", "Alice"))
	must(svc.AddMember(workspace, "m-bob", "Bob"))
	must(svc.AddMember(workspace, "m-carol", "Carol"))

	must(svc.AddTask(workspace, domain.Task{
		ID:             "t-parser",
		Title:          "Parser implementation",
		AssigneeID:     "m-alice",
		ParticipantIDs: []string{"m-alice", "m-bob"},
	}))
	must(svc.AddTask(workspace, domain.Task{
		ID:             "t-api",
		Title:          "API integration",
		AssigneeID:     "m-bob",
		ParticipantIDs: []string{"m-alice", "m-bob"},
	}))
	must(svc.AddTask(workspace, domain.Task{
		ID:             "t-docs",
		Title:          "User documentation",
		AssigneeID:     "m-carol",
		ParticipantIDs: []string{"m-carol"},
	}))

	activities := mockdata.GenerateActivities(42, clock.Add(-72*time.Hour), []mockdata.ActivityPlan{
		{MemberID: "m-alice", TaskID: "t-parser", Commits: 6, Comments: 3, Meetings: 2},
		{MemberID: "m-alice", TaskID: "t-api", Commits: 18, Comments: 8, Meetings: 4},
		{MemberID: "m-bob", TaskID: "t-api", Commits: 3, Comments: 2, Meetings: 1},
		{MemberID: "m-carol", TaskID: "t-docs", Commits: 5, Comments: 2, Meetings: 2},
	})
	for _, activity := range activities {
		must(svc.AddActivity(workspace, activity))
	}

	must(svc.AddOutput(workspace, domain.OutputEvidence{
		ID: "out-parser-core", MemberID: "m-alice", TaskID: "t-parser",
		Kind: domain.OutputCode, Title: "Parser core", Locator: "src/parser.go",
		Impact: 1, Status: domain.EvidenceVerified, Origin: "manual",
	}))
	must(svc.AddOutput(workspace, domain.OutputEvidence{
		ID: "out-api-glue", MemberID: "m-alice", TaskID: "t-api",
		Kind: domain.OutputCode, Title: "Integration glue", Locator: "src/api_glue.go",
		Impact: 1, Status: domain.EvidenceVerified, Origin: "manual",
	}))
	must(svc.AddOutput(workspace, domain.OutputEvidence{
		ID: "out-api-design", MemberID: "m-bob", TaskID: "t-api",
		Kind: domain.OutputDesign, Title: "API contract and failure model", Locator: "docs/api-design.md",
		Impact: 4, Status: domain.EvidenceVerified, Origin: "manual",
	}))
	must(svc.AddOutput(workspace, domain.OutputEvidence{
		ID: "out-api-code", MemberID: "m-bob", TaskID: "t-api",
		Kind: domain.OutputCode, Title: "API implementation", Locator: "src/api.go",
		Impact: 5, Status: domain.EvidenceVerified, Origin: "manual",
	}))
	must(svc.AddOutput(workspace, domain.OutputEvidence{
		ID: "out-docs", MemberID: "m-carol", TaskID: "t-docs",
		Kind: domain.OutputDocument, Title: "User guide", Locator: "docs/user-guide.md",
		Impact: 3, Status: domain.EvidenceVerified, Origin: "manual",
	}))

	revisionsBeforeAppeal := revisionSnapshot(workspace)
	appeal, err := svc.CreateAppeal(workspace, "appeal-alice-01", "m-alice",
		"The parser work also covered compatibility checks that were not linked in the original record.")
	must(err)
	material, affectedByAppeal, err := svc.AddAppealMaterial(workspace, appeal.ID, domain.AppealMaterial{
		TaskID: "t-parser", Kind: domain.OutputTest,
		Title: "Compatibility test matrix", Locator: "tests/compatibility_test.go",
		Description: "Covers formats omitted from the initial evidence graph.", Impact: 4,
	})
	must(err)

	revisedByAppeal := revisionSnapshotsOnlyChanged(workspace, revisionsBeforeAppeal)
	appealMaterialReport, err := svc.Adjudicate(workspace, service.AdjudicationRequest{
		ID: "adjudication-01", AppealID: appeal.ID,
		Reviewer: "human-reviewer",
		Notes:    "The linked test matrix was inspected and accepted.",
		Rulings: []domain.Ruling{{
			MaterialID: material.ID, Outcome: domain.EvidenceVerified,
			Impact: 4, Reason: "verified against compatibility matrix",
		}},
	})
	must(err)

	revisionsBeforeLeave := revisionSnapshot(workspace)
	affectedByLeave, err := svc.LeaveMember(workspace, "m-carol")
	must(err)
	revisedByLeave := revisionSnapshotsOnlyChanged(workspace, revisionsBeforeLeave)

	report := graph.BuildReport(workspace, svc.Now())
	if err := store.Save(workspacePath, workspace); err != nil {
		log.Fatalf("save workspace: %v", err)
	}
	if err := writeJSON(reportPath, report); err != nil {
		log.Fatalf("save report: %v", err)
	}

	fmt.Printf("workspace: %s\n", workspacePath)
	fmt.Printf("report:    %s\n", reportPath)
	fmt.Printf("anonymous activities generated locally: %d\n", len(activities))
	fmt.Printf("appeal material affected tasks: %s (revisions changed: %v)\n",
		affectedByAppeal, revisedByAppeal)
	fmt.Printf("manual decision: %s; original graph snapshots retained: %d\n",
		appealMaterialReport.Decision, len(appealMaterialReport.OriginalGraphs))
	fmt.Printf("departing member affected tasks: %s (revisions changed: %v)\n",
		affectedByLeave, revisedByLeave)
	printEvidenceSummary(report, "t-api")
}

func printEvidenceSummary(report graph.Report, taskID string) {
	for _, task := range report.Tasks {
		if task.TaskID != taskID {
			continue
		}
		fmt.Printf("task %s evidence summary (verified impact ordering):\n", taskID)
		for _, member := range task.Members {
			fmt.Printf("  %s: activity=%d commits (context), verified impact=%d, evidence=%d\n",
				member.MemberName, member.VisibleActivity.Commits,
				member.ActualOutput.VerifiedImpact, len(member.Evidence))
		}
	}
}

func revisionSnapshot(workspace *domain.Workspace) map[string]int {
	result := make(map[string]int, len(workspace.Graph.Tasks))
	for taskID, taskGraph := range workspace.Graph.Tasks {
		result[taskID] = taskGraph.Revision
	}
	return result
}

func revisionSnapshotsOnlyChanged(workspace *domain.Workspace, before map[string]int) map[string]int {
	result := map[string]int{}
	for taskID, taskGraph := range workspace.Graph.Tasks {
		if before[taskID] != taskGraph.Revision {
			result[taskID] = taskGraph.Revision
		}
	}
	return result
}

func writeJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
