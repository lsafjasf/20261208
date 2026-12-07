package drill

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"policyreview/internal/app"
	"policyreview/internal/mock"
	"policyreview/internal/model"
	"policyreview/internal/review"
	"policyreview/internal/store"
)

type Check struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

type Report struct {
	GeneratedAt       time.Time                `json:"generatedAt"`
	Scenario          string                   `json:"scenario"`
	InitialScan       model.Scan               `json:"initialScan"`
	Rescan            model.Scan               `json:"rescan"`
	InitialOutcomes   map[string]model.Outcome `json:"initialOutcomes"`
	InitialIssueCount map[model.Outcome]int    `json:"initialIssueCount"`
	Supplement        model.SupplementalResult `json:"supplement"`
	Appeal            model.Appeal             `json:"appeal"`
	FinalScan         model.Scan               `json:"finalScan"`
	FinalOutcomes     map[string]model.Outcome `json:"finalOutcomes"`
	Changes           map[string][]string      `json:"changes"`
	Checks            []Check                  `json:"checks"`
}

func Run(now time.Time) (*store.Bundle, Report) {
	bundle := mock.NewBundle()
	service := &app.Service{
		Workspace:     bundle.Workspace,
		Permissions:   bundle.Permissions,
		Supplementals: bundle.Supplementals,
	}
	report := Report{
		GeneratedAt: now,
		Scenario:    "相似删除条款本地 mock：扫描 -> 重复扫描 -> 单控制项补证 -> 单控制项申诉 -> 再扫描",
		Changes:     map[string][]string{},
		Checks:      []Check{},
	}

	initial := review.RunScan(bundle.Workspace, now)
	report.InitialScan = initial.Scan
	report.InitialOutcomes = outcomes(bundle.Workspace)
	report.InitialIssueCount = countIssues(bundle.Workspace)

	rescan := review.RunScan(bundle.Workspace, now.Add(time.Minute))
	report.Rescan = rescan.Scan
	report.Checks = append(report.Checks, Check{
		Name:   "repeated_scan_is_idempotent",
		Passed: rescan.Scan.NewIssues == 0,
		Detail: fmt.Sprintf("first new=%d, repeated new=%d", initial.Scan.NewIssues, rescan.Scan.NewIssues),
	})
	report.Checks = append(report.Checks, Check{
		Name:   "three_issue_kinds_are_distinct",
		Passed: distinctProblemKinds(report.InitialIssueCount),
		Detail: fmt.Sprintf("missing=%d insufficient=%d expired=%d versionMismatch=%d",
			report.InitialIssueCount[model.OutcomeMissing],
			report.InitialIssueCount[model.OutcomeInsufficientExplanation],
			report.InitialIssueCount[model.OutcomeExpiredEvidence],
			report.InitialIssueCount[model.OutcomeVersionMismatch]),
	})

	beforeSupplement := snapshot(bundle.Workspace)
	supplement, err := service.Supplement(app.SupplementRequest{
		ControlID:       "CTL-002",
		AttachmentID:    "ATT-002B",
		Actor:           "policy-owner",
		ActorRole:       "policy_owner",
		At:              now.Add(2 * time.Minute),
		ExpiresAt:       date(2027, 6, 30),
		CoveredElements: []string{"deletion_process", "audit_log"},
		Note:            "2026 年删除流程与审计记录补证",
	})
	if err != nil {
		report.Checks = append(report.Checks, Check{Name: "supplement_applied", Passed: false, Detail: err.Error()})
	} else {
		report.Supplement = supplement
		afterSupplement := snapshot(bundle.Workspace)
		changed := changedControls(beforeSupplement, afterSupplement)
		report.Changes["supplement"] = changed
		report.Checks = append(report.Checks, Check{
			Name:   "new_evidence_reopens_only_target_control",
			Passed: len(changed) == 1 && changed[0] == "CTL-002" && supplement.Reopened,
			Detail: fmt.Sprintf("reopened=%t changed=%v affected=%v", supplement.Reopened, changed, supplement.AffectedControlIDs),
		})
	}

	appeal, err := service.FileAppeal(app.AppealRequest{
		ControlID:         "CTL-005",
		Actor:             "control-owner",
		ActorRole:         "control_owner",
		Reason:            "相似删除条款的附件仍为 v1，但控制项 owner 已确认附件内容对应 v2，逐项申诉成立",
		At:                now.Add(3 * time.Minute),
		RequestedOutcome:  model.OutcomePassed,
		RequestedDeadline: date(2027, 1, 15),
	})
	if err != nil {
		report.Checks = append(report.Checks, Check{Name: "appeal_filed", Passed: false, Detail: err.Error()})
	} else {
		beforeAppeal := snapshot(bundle.Workspace)
		decided, err := service.Decide(app.DecisionRequest{
			AppealID:  appeal.ID,
			Actor:     "compliance-manager",
			ActorRole: "compliance_manager",
			Granted:   true,
			Note:      "依据 owner 确认与附件内容比对，逐项成立",
			At:        now.Add(4 * time.Minute),
		})
		if err != nil {
			report.Checks = append(report.Checks, Check{Name: "appeal_granted", Passed: false, Detail: err.Error()})
		} else {
			report.Appeal = decided
			afterAppeal := snapshot(bundle.Workspace)
			changed := changedControls(beforeAppeal, afterAppeal)
			report.Changes["appeal"] = changed
			control := bundle.Workspace.Control("CTL-005")
			report.Checks = append(report.Checks, Check{
				Name: "successful_appeal_changes_only_target_judgment_and_deadline",
				Passed: len(changed) == 1 && changed[0] == "CTL-005" && control.Outcome == model.OutcomePassed &&
					control.SupplementDeadline.Equal(*date(2027, 1, 15)),
				Detail: fmt.Sprintf("changed=%v outcome=%s deadline=%s", changed, control.Outcome, control.SupplementDeadline.Format("2006-01-02")),
			})
		}
	}

	final := review.RunScan(bundle.Workspace, now.Add(5*time.Minute))
	report.FinalScan = final.Scan
	report.FinalOutcomes = outcomes(bundle.Workspace)
	report.Checks = append(report.Checks,
		Check{
			Name: "closed_issues_are_not_recounted",
			Passed: final.Scan.NewIssues == 0 && bundle.Workspace.Control("CTL-002").Outcome == model.OutcomePassed &&
				bundle.Workspace.Control("CTL-005").Outcome == model.OutcomePassed,
			Detail: fmt.Sprintf("new=%d ignoredClosed=%d CTL-002=%s CTL-005=%s",
				final.Scan.NewIssues, final.Scan.IgnoredClosed,
				bundle.Workspace.Control("CTL-002").Outcome, bundle.Workspace.Control("CTL-005").Outcome),
		},
		Check{
			Name:   "supplement_and_permission_basis_are_json_documents",
			Passed: len(bundle.Supplementals.Results) == 1 && len(bundle.Permissions.Controls) == len(bundle.Workspace.Controls),
			Detail: fmt.Sprintf("supplementalResults=%d permissionControls=%d", len(bundle.Supplementals.Results), len(bundle.Permissions.Controls)),
		},
	)
	return bundle, report
}

func outcomes(workspace *model.Workspace) map[string]model.Outcome {
	result := make(map[string]model.Outcome, len(workspace.Controls))
	for _, control := range workspace.Controls {
		result[control.ID] = control.Outcome
	}
	return result
}

func countIssues(workspace *model.Workspace) map[model.Outcome]int {
	result := map[model.Outcome]int{}
	for _, control := range workspace.Controls {
		if control.Outcome.IsIssue() {
			result[control.Outcome]++
		}
	}
	return result
}

func distinctProblemKinds(counts map[model.Outcome]int) bool {
	return counts[model.OutcomeMissing] > 0 &&
		counts[model.OutcomeInsufficientExplanation] > 0 &&
		counts[model.OutcomeExpiredEvidence] > 0 &&
		counts[model.OutcomeVersionMismatch] > 0
}

func snapshot(workspace *model.Workspace) map[string]string {
	result := make(map[string]string, len(workspace.Controls))
	for _, control := range workspace.Controls {
		data, _ := json.Marshal(control)
		result[control.ID] = string(data)
	}
	return result
}

func changedControls(before, after map[string]string) []string {
	changed := make([]string, 0)
	for id, value := range after {
		if before[id] != value {
			changed = append(changed, id)
		}
	}
	sort.Strings(changed)
	return changed
}

func date(year int, month time.Month, day int) *time.Time {
	value := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	return &value
}
