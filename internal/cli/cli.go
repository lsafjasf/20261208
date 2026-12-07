package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"policyreview/internal/drill"
	"policyreview/internal/mock"
	"policyreview/internal/model"
	"policyreview/internal/review"
	"policyreview/internal/store"
)

const usage = `policyreview - 制度审核控制项工作台（Go 1.24，仅标准库）

用法:
  policyreview init       [-dir artifacts]
  policyreview drill      [-dir artifacts] [-now RFC3339]
  policyreview scan       [-dir artifacts] [-now RFC3339]
  policyreview status     [-dir artifacts]
  policyreview supplement -dir artifacts -control CTL-002 -attachment ATT-002B -actor NAME -role policy_owner [-covered a,b] [-expires 2027-06-30] [-note TEXT]
  policyreview appeal     -dir artifacts -control CTL-005 -actor NAME -role control_owner -reason TEXT [-outcome passed] [-deadline 2027-01-15]
  policyreview decide     -dir artifacts -appeal APL-0001 -actor NAME -role compliance_manager -grant=true [-note TEXT]

规则:
  - missing / insufficient_explanation / expired_evidence / version_mismatch 分别记录，不合并为“不通过”。
  - 补证只重开目标控制项；申诉按控制项逐项提交和裁决。
  - 重复扫描不会重新计入已关闭问题。
`

func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		fmt.Fprint(stdout, usage)
		return 2
	}
	var err error
	switch args[1] {
	case "init":
		err = runInit(args[2:], stdout)
	case "drill":
		err = runDrill(args[2:], stdout)
	case "scan":
		err = runScan(args[2:], stdout)
	case "status":
		err = runStatus(args[2:], stdout)
	case "supplement":
		err = runSupplement(args[2:], stdout)
	case "appeal":
		err = runAppeal(args[2:], stdout)
	case "decide":
		err = runDecide(args[2:], stdout)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		err = fmt.Errorf("unknown command %q", args[1])
	}
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

func runInit(args []string, stdout io.Writer) error {
	flags := newFlags("init")
	dir := flags.string("dir", "artifacts", "workspace directory")
	if err := flags.parse(args); err != nil {
		return err
	}
	bundle := mock.NewBundle()
	destination := store.New(*dir)
	if err := destination.Save(bundle); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "initialized %s with %d controls\n", *dir, len(bundle.Workspace.Controls))
	return nil
}

func runDrill(args []string, stdout io.Writer) error {
	flags := newFlags("drill")
	dir := flags.string("dir", "artifacts", "workspace directory")
	nowText := flags.string("now", "2026-12-08T00:00:00Z", "scenario start time (RFC3339)")
	if err := flags.parse(args); err != nil {
		return err
	}
	now, err := time.Parse(time.RFC3339, *nowText)
	if err != nil {
		return fmt.Errorf("parse -now: %w", err)
	}
	bundle, report := drill.Run(now)
	destination := store.New(*dir)
	if err := destination.Save(bundle); err != nil {
		return err
	}
	if err := destination.SaveDrill(report); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "scenario: %s\n", report.Scenario)
	fmt.Fprintf(stdout, "initial: missing=%d insufficient=%d expired=%d versionMismatch=%d\n",
		report.InitialIssueCount[model.OutcomeMissing],
		report.InitialIssueCount[model.OutcomeInsufficientExplanation],
		report.InitialIssueCount[model.OutcomeExpiredEvidence],
		report.InitialIssueCount[model.OutcomeVersionMismatch])
	failed := false
	for _, check := range report.Checks {
		status := "PASS"
		if !check.Passed {
			status = "FAIL"
			failed = true
		}
		fmt.Fprintf(stdout, "[%s] %s: %s\n", status, check.Name, check.Detail)
	}
	fmt.Fprintf(stdout, "wrote %s, %s, %s, %s\n",
		destination.WorkspacePath(), destination.SupplementalPath(),
		destination.PermissionsPath(), destination.DrillPath())
	if failed {
		return fmt.Errorf("one or more drill checks failed")
	}
	return nil
}

func runScan(args []string, stdout io.Writer) error {
	flags := newFlags("scan")
	dir := flags.string("dir", "artifacts", "workspace directory")
	nowText := flags.string("now", "", "scan time (RFC3339, defaults to now)")
	if err := flags.parse(args); err != nil {
		return err
	}
	now, err := scanTime(*nowText)
	if err != nil {
		return err
	}
	bundle, err := store.New(*dir).Load()
	if err != nil {
		return err
	}
	summary := review.RunScan(bundle.Workspace, now)
	if err := store.New(*dir).Save(bundle); err != nil {
		return err
	}
	return printJSON(stdout, summary.Scan)
}

func runStatus(args []string, stdout io.Writer) error {
	flags := newFlags("status")
	dir := flags.string("dir", "artifacts", "workspace directory")
	if err := flags.parse(args); err != nil {
		return err
	}
	bundle, err := store.New(*dir).Load()
	if err != nil {
		return err
	}
	status := struct {
		PolicyID       string            `json:"policyId"`
		PolicyVersion  string            `json:"policyVersion"`
		Revision       int               `json:"revision"`
		Outcomes       map[string]string `json:"outcomes"`
		OpenIssues     int               `json:"openIssues"`
		ClosedIssues   int               `json:"closedIssues"`
		PendingAppeals int               `json:"pendingAppeals"`
		Scans          int               `json:"scans"`
		Submissions    int               `json:"supplementalResults"`
		Permissions    int               `json:"permissionBasisRecords"`
	}{
		PolicyID:       bundle.Workspace.PolicyID,
		PolicyVersion:  bundle.Workspace.PolicyVersion,
		Revision:       bundle.Workspace.Revision,
		Outcomes:       map[string]string{},
		Scans:          len(bundle.Workspace.Scans),
		Submissions:    len(bundle.Supplementals.Results),
		Permissions:    len(bundle.Permissions.Controls),
		PendingAppeals: 0,
	}
	for _, control := range bundle.Workspace.Controls {
		status.Outcomes[control.ID] = string(control.Outcome)
		if control.Issue != nil {
			if control.Issue.Status == model.IssueClosed {
				status.ClosedIssues++
			} else {
				status.OpenIssues++
			}
		}
	}
	for _, appeal := range bundle.Workspace.Appeals {
		if appeal.Status == model.AppealPending {
			status.PendingAppeals++
		}
	}
	return printJSON(stdout, status)
}

func scanTime(value string) (time.Time, error) {
	if value == "" {
		return time.Now().UTC(), nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse -now: %w", err)
	}
	return parsed, nil
}

func parseDay(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		return &parsed, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, fmt.Errorf("parse date %q: expected YYYY-MM-DD or RFC3339", value)
	}
	return &parsed, nil
}

func splitList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func printJSON(writer io.Writer, value any) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

type flagValues struct {
	set *flag.FlagSet
}

func newFlags(name string) *flagValues {
	set := flag.NewFlagSet(name, flag.ContinueOnError)
	set.SetOutput(io.Discard)
	return &flagValues{set: set}
}

func (f *flagValues) string(name, fallback, help string) *string {
	return f.set.String(name, fallback, help)
}

func (f *flagValues) bool(name string, fallback bool, help string) *bool {
	return f.set.Bool(name, fallback, help)
}

func (f *flagValues) parse(args []string) error {
	return f.set.Parse(args)
}
