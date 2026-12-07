package graph

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"contribution/internal/domain"
)

const (
	EdgePerformedCommit  = "performed_commit"
	EdgePerformedComment = "performed_comment"
	EdgePerformedMeeting = "performed_meeting"
	EdgeActivityOnTask   = "activity_on_task"
	EdgeProducedOutput   = "produced_output"
	EdgeOutputOnTask     = "output_on_task"
	EdgeAssigned         = "assigned_to_task"
	EdgeMemberDeparted   = "member_left_task"
)

func RecalculateAll(workspace *domain.Workspace, reason string, at time.Time) error {
	taskIDs := make([]string, 0, len(workspace.Tasks))
	for _, task := range workspace.Tasks {
		taskIDs = append(taskIDs, task.ID)
	}
	return Recalculate(workspace, taskIDs, reason, at)
}

// Recalculate updates only the requested task graphs. It is deliberately
// granular so an appeal or a departure cannot invalidate unrelated tasks.
func Recalculate(workspace *domain.Workspace, taskIDs []string, reason string, at time.Time) error {
	if len(taskIDs) == 0 {
		return nil
	}
	tasks := make(map[string]domain.Task, len(workspace.Tasks))
	for _, task := range workspace.Tasks {
		tasks[task.ID] = task
	}
	members := make(map[string]domain.Member, len(workspace.Members))
	for _, member := range workspace.Members {
		members[member.ID] = member
	}

	sortedIDs := append([]string(nil), taskIDs...)
	slices.Sort(sortedIDs)
	sortedIDs = slices.Compact(sortedIDs)
	for _, taskID := range sortedIDs {
		if _, ok := tasks[taskID]; !ok {
			return fmt.Errorf("unknown task %q", taskID)
		}
	}

	if workspace.Graph.Tasks == nil {
		workspace.Graph.Tasks = make(map[string]domain.TaskGraph)
	}
	for _, taskID := range sortedIDs {
		previous := workspace.Graph.Tasks[taskID]
		workspace.Graph.Tasks[taskID] = buildTaskGraph(
			tasks[taskID],
			members,
			workspace.Activities,
			workspace.Outputs,
			previous.Revision+1,
			reason,
			at,
		)
	}
	workspace.Graph.CompiledAt = at
	return nil
}

func buildTaskGraph(
	task domain.Task,
	members map[string]domain.Member,
	activities []domain.Activity,
	outputs []domain.OutputEvidence,
	revision int,
	reason string,
	at time.Time,
) domain.TaskGraph {
	nodes := map[string]domain.GraphNode{}
	edges := map[string]domain.GraphEdge{}
	memberIDs := map[string]struct{}{}

	addMember := func(memberID string) {
		member, ok := members[memberID]
		if !ok {
			return
		}
		memberIDs[memberID] = struct{}{}
		nodes[nodeMember(memberID)] = domain.GraphNode{
			ID:    nodeMember(memberID),
			Kind:  "member",
			RefID: memberID,
			Label: member.Name,
			Fields: map[string]string{
				"status": string(member.Status),
			},
		}
	}
	addEdge := func(edge domain.GraphEdge) {
		edges[edge.ID] = edge
	}

	nodes[nodeTask(task.ID)] = domain.GraphNode{
		ID:    nodeTask(task.ID),
		Kind:  "task",
		RefID: task.ID,
		Label: task.Title,
		Fields: map[string]string{
			"status": string(task.Status),
		},
	}

	if task.AssigneeID != "" {
		addMember(task.AssigneeID)
		if _, ok := members[task.AssigneeID]; ok {
			addEdge(domain.GraphEdge{
				ID:     edgeID("task", task.ID, "assignee", task.AssigneeID),
				From:   nodeMember(task.AssigneeID),
				To:     nodeTask(task.ID),
				Kind:   EdgeAssigned,
				Source: "task_assignment",
			})
		}
	}
	for _, memberID := range task.ParticipantIDs {
		addMember(memberID)
		if _, ok := members[memberID]; ok {
			addEdge(domain.GraphEdge{
				ID:     edgeID("task", task.ID, "participant", memberID),
				From:   nodeMember(memberID),
				To:     nodeTask(task.ID),
				Kind:   EdgeAssigned,
				Source: "task_participant",
			})
		}
	}

	for _, activity := range activities {
		if activity.TaskID != task.ID {
			continue
		}
		if _, ok := members[activity.MemberID]; !ok {
			continue
		}
		addMember(activity.MemberID)
		label := activity.Summary
		if label == "" {
			label = string(activity.Kind)
		}
		nodes[nodeActivity(activity.ID)] = domain.GraphNode{
			ID:    nodeActivity(activity.ID),
			Kind:  "activity",
			RefID: activity.ID,
			Label: label,
			Fields: map[string]string{
				"kind":             string(activity.Kind),
				"source":           activity.Source,
				"anonymous":        fmt.Sprintf("%t", activity.Anonymous),
				"occurred_at":      activity.OccurredAt.Format(time.RFC3339),
				"anonymous_as":     activity.AnonymousAs,
				"visible_activity": "true",
			},
		}
		addEdge(domain.GraphEdge{
			ID:         edgeID("member", activity.MemberID, "activity", activity.ID),
			From:       nodeMember(activity.MemberID),
			To:         nodeActivity(activity.ID),
			Kind:       performedEdge(activity.Kind),
			ActivityID: activity.ID,
			Source:     activity.Source,
		})
		addEdge(domain.GraphEdge{
			ID:         edgeID("activity", activity.ID, "task", task.ID),
			From:       nodeActivity(activity.ID),
			To:         nodeTask(task.ID),
			Kind:       EdgeActivityOnTask,
			ActivityID: activity.ID,
			Source:     activity.Source,
		})
	}

	for _, output := range outputs {
		if output.TaskID != task.ID {
			continue
		}
		if _, ok := members[output.MemberID]; !ok {
			continue
		}
		addMember(output.MemberID)
		nodes[nodeEvidence(output.ID)] = domain.GraphNode{
			ID:    nodeEvidence(output.ID),
			Kind:  "output_evidence",
			RefID: output.ID,
			Label: output.Title,
			Fields: map[string]string{
				"kind":        string(output.Kind),
				"status":      string(output.Status),
				"impact":      fmt.Sprintf("%d", output.Impact),
				"locator":     output.Locator,
				"origin":      output.Origin,
				"appeal_id":   output.AppealID,
				"material_id": output.MaterialID,
			},
		}
		addEdge(domain.GraphEdge{
			ID:         edgeID("member", output.MemberID, "evidence", output.ID),
			From:       nodeMember(output.MemberID),
			To:         nodeEvidence(output.ID),
			Kind:       EdgeProducedOutput,
			EvidenceID: output.ID,
			Source:     output.Origin,
		})
		addEdge(domain.GraphEdge{
			ID:         edgeID("evidence", output.ID, "task", task.ID),
			From:       nodeEvidence(output.ID),
			To:         nodeTask(task.ID),
			Kind:       EdgeOutputOnTask,
			EvidenceID: output.ID,
			Source:     output.Origin,
		})
	}

	for memberID := range memberIDs {
		member, ok := members[memberID]
		if !ok || member.Status != domain.MemberLeft {
			continue
		}
		addEdge(domain.GraphEdge{
			ID:     edgeID("member", memberID, "departed", task.ID),
			From:   nodeMember(memberID),
			To:     nodeTask(task.ID),
			Kind:   EdgeMemberDeparted,
			Source: "member_departure",
		})
	}

	contributions := buildContributions(task.ID, memberIDs, members, activities, outputs)
	return domain.TaskGraph{
		TaskID:         task.ID,
		Revision:       revision,
		RecalculatedAt: at,
		Reason:         reason,
		Nodes:          sortedNodes(nodes),
		Edges:          sortedEdges(edges),
		Contributions:  contributions,
	}
}

func buildContributions(
	taskID string,
	memberIDs map[string]struct{},
	members map[string]domain.Member,
	activities []domain.Activity,
	outputs []domain.OutputEvidence,
) []domain.MemberContribution {
	activityByMember := map[string]domain.ActivitySummary{}
	outputsByMember := map[string][]domain.OutputEvidence{}
	for _, activity := range activities {
		if activity.TaskID != taskID {
			continue
		}
		summary := activityByMember[activity.MemberID]
		switch activity.Kind {
		case domain.ActivityCommit:
			summary.Commits++
		case domain.ActivityComment:
			summary.Comments++
		case domain.ActivityMeeting:
			summary.Meetings++
		}
		summary.Total++
		activityByMember[activity.MemberID] = summary
	}
	for _, output := range outputs {
		if output.TaskID == taskID {
			outputsByMember[output.MemberID] = append(outputsByMember[output.MemberID], output)
		}
	}

	result := make([]domain.MemberContribution, 0, len(memberIDs))
	for memberID := range memberIDs {
		member, ok := members[memberID]
		if !ok {
			continue
		}
		contribution := domain.MemberContribution{
			MemberID:        member.ID,
			MemberName:      member.Name,
			Departed:        member.Status == domain.MemberLeft,
			VisibleActivity: activityByMember[member.ID],
			Evidence:        make([]domain.ContributionEvidence, 0, len(outputsByMember[member.ID])),
		}
		for _, output := range outputsByMember[member.ID] {
			switch output.Status {
			case domain.EvidenceProposed:
				contribution.ActualOutput.Proposed++
			case domain.EvidenceVerified:
				contribution.ActualOutput.Verified++
				contribution.ActualOutput.VerifiedImpact += output.Impact
			case domain.EvidenceRejected:
				contribution.ActualOutput.Rejected++
			}
			contribution.Evidence = append(contribution.Evidence, domain.ContributionEvidence{
				EvidenceID: output.ID,
				Kind:       output.Kind,
				Title:      output.Title,
				Locator:    output.Locator,
				Status:     output.Status,
				Impact:     output.Impact,
				Origin:     output.Origin,
			})
		}
		sort.Slice(contribution.Evidence, func(i, j int) bool {
			return contribution.Evidence[i].EvidenceID < contribution.Evidence[j].EvidenceID
		})
		result = append(result, contribution)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].MemberID < result[j].MemberID
	})
	return result
}

func sortedNodes(nodes map[string]domain.GraphNode) []domain.GraphNode {
	result := make([]domain.GraphNode, 0, len(nodes))
	for _, node := range nodes {
		result = append(result, node)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Kind != result[j].Kind {
			return result[i].Kind < result[j].Kind
		}
		return result[i].ID < result[j].ID
	})
	return result
}

func sortedEdges(edges map[string]domain.GraphEdge) []domain.GraphEdge {
	result := make([]domain.GraphEdge, 0, len(edges))
	for _, edge := range edges {
		result = append(result, edge)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})
	return result
}

func performedEdge(kind domain.ActivityKind) string {
	switch kind {
	case domain.ActivityCommit:
		return EdgePerformedCommit
	case domain.ActivityComment:
		return EdgePerformedComment
	case domain.ActivityMeeting:
		return EdgePerformedMeeting
	default:
		return "performed_activity"
	}
}

func nodeMember(id string) string   { return "member:" + id }
func nodeTask(id string) string     { return "task:" + id }
func nodeActivity(id string) string { return "activity:" + id }
func nodeEvidence(id string) string { return "evidence:" + id }

func edgeID(kind, fromID, relation, toID string) string {
	return fmt.Sprintf("edge:%s:%s:%s:%s", kind, fromID, relation, toID)
}

var ErrNoMembers = errors.New("task has no member contributions")
