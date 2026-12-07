package review

import (
	"fmt"
	"time"

	"policyreview/internal/model"
)

func RunScan(workspace *model.Workspace, now time.Time) ScanSummary {
	scan := model.Scan{
		ID:        fmt.Sprintf("SCN-%04d", len(workspace.Scans)+1),
		StartedAt: now,
		Findings:  make([]model.ScanFinding, 0, len(workspace.Controls)),
	}
	byKind := make(map[model.Outcome]int)

	for _, control := range workspace.Controls {
		evaluation := Evaluate(workspace, control, now)
		control.Binding = evaluation.Binding
		finding := model.ScanFinding{
			ControlID: control.ID,
			Kind:      evaluation.Outcome,
			Reason:    evaluation.Reason,
		}

		if control.Issue != nil && control.Issue.Status == model.IssueClosed {
			scan.IgnoredClosed++
			finding.Reason = "closed issue is retained; repeated scan does not recount it"
			scan.Findings = append(scan.Findings, finding)
			continue
		}

		switch {
		case !evaluation.Outcome.IsIssue():
			control.Outcome = model.OutcomePassed
			if control.Issue != nil && control.Issue.Status != model.IssueClosed {
				control.Issue.Status = model.IssueClosed
				control.Issue.ClosedAt = timePtr(now)
				control.Issue.ClosureBasis = "review_passed"
				scan.ResolvedIssues++
			}
		case control.Issue == nil:
			control.Outcome = evaluation.Outcome
			control.Issue = newIssue(control, evaluation, now)
			scan.NewIssues++
			finding.Counted = true
			byKind[evaluation.Outcome]++
		case control.Issue.Kind == evaluation.Outcome && control.Issue.Fingerprint == Fingerprint(evaluation):
			control.Outcome = evaluation.Outcome
			control.Issue.LastObserved = now
			scan.ExistingIssues++
			byKind[evaluation.Outcome]++
		default:
			control.Outcome = evaluation.Outcome
			control.Issue.Kind = evaluation.Outcome
			control.Issue.Summary = evaluation.Reason
			control.Issue.Fingerprint = Fingerprint(evaluation)
			control.Issue.LastObserved = now
			scan.ChangedIssues++
			finding.Counted = true
			byKind[evaluation.Outcome]++
		}
		scan.Findings = append(scan.Findings, finding)
	}

	workspace.Scans = append(workspace.Scans, scan)
	workspace.Revision++
	workspace.Audit = append(workspace.Audit, model.AuditEvent{
		ID:     fmt.Sprintf("AUD-%04d", len(workspace.Audit)+1),
		At:     now,
		Action: "scan",
		Detail: fmt.Sprintf("new=%d changed=%d existing=%d ignoredClosed=%d resolved=%d",
			scan.NewIssues, scan.ChangedIssues, scan.ExistingIssues, scan.IgnoredClosed, scan.ResolvedIssues),
	})
	return ScanSummary{Scan: scan, ByKind: byKind}
}

func newIssue(control *model.Control, evaluation Evaluation, now time.Time) *model.Issue {
	return &model.Issue{
		ID:            control.ID + "-issue",
		Kind:          evaluation.Outcome,
		Status:        model.IssueOpen,
		Summary:       evaluation.Reason,
		Fingerprint:   Fingerprint(evaluation),
		Occurrences:   1,
		FirstDetected: now,
		LastObserved:  now,
	}
}

func timePtr(value time.Time) *time.Time {
	return &value
}
