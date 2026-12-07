package graph

import (
	"sort"
	"time"

	"contribution/internal/domain"
)

const ReportBasis = "Actual output is ordered by verified evidence impact. Visible activity is context only and is never used as a substitute for evidence."

type Report struct {
	GeneratedAt time.Time    `json:"generated_at"`
	Basis       string       `json:"basis"`
	Tasks       []TaskReport `json:"tasks"`
}

type TaskReport struct {
	TaskID         string            `json:"task_id"`
	TaskTitle      string            `json:"task_title"`
	TaskStatus     domain.TaskStatus `json:"task_status"`
	Revision       int               `json:"revision"`
	RecalculatedAt time.Time         `json:"recalculated_at"`
	Reason         string            `json:"reason"`
	Members        []MemberReport    `json:"members"`
}

type MemberReport struct {
	MemberID        string                        `json:"member_id"`
	MemberName      string                        `json:"member_name"`
	Departed        bool                          `json:"departed"`
	VisibleActivity domain.ActivitySummary        `json:"visible_activity"`
	ActualOutput    domain.OutputSummary          `json:"actual_output"`
	Evidence        []domain.ContributionEvidence `json:"evidence"`
}

func BuildReport(workspace *domain.Workspace, at time.Time) Report {
	tasksByID := make(map[string]domain.Task, len(workspace.Tasks))
	for _, task := range workspace.Tasks {
		tasksByID[task.ID] = task
	}
	report := Report{
		GeneratedAt: at,
		Basis:       ReportBasis,
		Tasks:       make([]TaskReport, 0, len(workspace.Graph.Tasks)),
	}
	for taskID, taskGraph := range workspace.Graph.Tasks {
		task, ok := tasksByID[taskID]
		if !ok {
			continue
		}
		taskReport := TaskReport{
			TaskID:         task.ID,
			TaskTitle:      task.Title,
			TaskStatus:     task.Status,
			Revision:       taskGraph.Revision,
			RecalculatedAt: taskGraph.RecalculatedAt,
			Reason:         taskGraph.Reason,
			Members:        make([]MemberReport, 0, len(taskGraph.Contributions)),
		}
		for _, contribution := range taskGraph.Contributions {
			evidence := append([]domain.ContributionEvidence(nil), contribution.Evidence...)
			taskReport.Members = append(taskReport.Members, MemberReport{
				MemberID:        contribution.MemberID,
				MemberName:      contribution.MemberName,
				Departed:        contribution.Departed,
				VisibleActivity: contribution.VisibleActivity,
				ActualOutput:    contribution.ActualOutput,
				Evidence:        evidence,
			})
		}
		sort.Slice(taskReport.Members, func(i, j int) bool {
			left, right := taskReport.Members[i], taskReport.Members[j]
			if left.ActualOutput.VerifiedImpact != right.ActualOutput.VerifiedImpact {
				return left.ActualOutput.VerifiedImpact > right.ActualOutput.VerifiedImpact
			}
			if left.ActualOutput.Verified != right.ActualOutput.Verified {
				return left.ActualOutput.Verified > right.ActualOutput.Verified
			}
			return left.MemberID < right.MemberID
		})
		report.Tasks = append(report.Tasks, taskReport)
	}
	sort.Slice(report.Tasks, func(i, j int) bool {
		return report.Tasks[i].TaskID < report.Tasks[j].TaskID
	})
	return report
}
