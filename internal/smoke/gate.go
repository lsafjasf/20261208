package smoke

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type GateOptions struct {
	ReceiptPath       string
	RunReportPath     string
	BaselinePath      string
	ExpectedService   string
	ExpectedVersion   string
	ExpectedReleaseID string
	ExpectedRunID     string
	CurrentPercent    int
	TargetPercent     int
	Now               func() time.Time
}

func EvaluateGate(options GateOptions) GateDecision {
	now := options.Now
	if now == nil {
		now = time.Now
	}
	decision := GateDecision{
		Schema:    SchemaVersion,
		CheckedAt: now().UTC(),
		Reasons:   make([]string, 0),
		Failures:  make([]GateFailure, 0),
		Traffic: TrafficDecision{
			CurrentPercent: options.CurrentPercent,
			TargetPercent:  options.TargetPercent,
			Expanded:       false,
		},
	}

	var receipt Receipt
	if err := readJSON(options.ReceiptPath, &receipt); err != nil {
		gateDeny(&decision, "receipt_unreadable", err.Error())
		return decision
	}
	decision.ReceiptID = receipt.ReceiptID
	decision.RunID = receipt.RunID
	decision.Service = receipt.Service
	decision.Version = receipt.Version

	if !VerifyReceiptChecksum(receipt) {
		gateDeny(&decision, "receipt_checksum_mismatch", "receipt content was modified after sealing")
		return decision
	}
	if !receipt.Issued || !receipt.Passed {
		gateDeny(&decision, "receipt_not_successful", summarizeReceiptReasons(receipt.Reasons))
		return decision
	}
	if receipt.ProbeCount <= 0 {
		gateDeny(&decision, "receipt_empty", "receipt contains no probe results")
		return decision
	}
	if receipt.SuccessCount != receipt.ProbeCount || receipt.TimeoutCount != 0 || receipt.BusinessFailureCount != 0 {
		gateDeny(&decision, "receipt_incomplete", "receipt does not contain 100% successful probes")
		return decision
	}
	if receipt.BaselineVersion == "" || receipt.BaselineVersion != receipt.Version {
		gateDeny(&decision, "baseline_version_mismatch", "baseline version is missing or differs from the release version")
		return decision
	}
	if receipt.BaselineRunID == "" || receipt.BaselineRunID == receipt.RunID {
		gateDeny(&decision, "baseline_not_previous_attempt", "baseline must be a previous same-version attempt")
		return decision
	}
	checkExpectedReceiptFields(&decision, receipt, options)
	if len(decision.Reasons) > 0 {
		return decision
	}

	verifyOptionalRunReport(&decision, options, receipt)
	verifyOptionalBaseline(&decision, options, receipt)
	if len(decision.Reasons) > 0 {
		return decision
	}

	decision.Allowed = true
	decision.Traffic.Expanded = options.TargetPercent > options.CurrentPercent
	return decision
}

func checkExpectedReceiptFields(decision *GateDecision, receipt Receipt, options GateOptions) {
	if options.ExpectedService != "" && receipt.Service != options.ExpectedService {
		gateDeny(decision, "service_mismatch", fmt.Sprintf("receipt service %q, expected %q", receipt.Service, options.ExpectedService))
	}
	if options.ExpectedVersion != "" && receipt.Version != options.ExpectedVersion {
		gateDeny(decision, "version_mismatch", fmt.Sprintf("receipt version %q, expected %q", receipt.Version, options.ExpectedVersion))
	}
	if options.ExpectedReleaseID != "" && receipt.ReleaseID != options.ExpectedReleaseID {
		gateDeny(decision, "release_mismatch", fmt.Sprintf("receipt release %q, expected %q", receipt.ReleaseID, options.ExpectedReleaseID))
	}
	if options.ExpectedRunID != "" && receipt.RunID != options.ExpectedRunID {
		gateDeny(decision, "run_mismatch", fmt.Sprintf("receipt run %q, expected %q", receipt.RunID, options.ExpectedRunID))
	}
}

func verifyOptionalRunReport(decision *GateDecision, options GateOptions, receipt Receipt) {
	path := options.RunReportPath
	required := path != ""
	if path == "" {
		path = filepath.Join(filepath.Dir(options.ReceiptPath), FileRun)
	}
	if path == "" {
		return
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) && !required {
		return
	}
	var report RunReport
	if err := readJSON(path, &report); err != nil {
		gateDeny(decision, "run_report_unreadable", err.Error())
		return
	}
	if report.RunID != receipt.RunID || report.Service != receipt.Service || report.Version != receipt.Version ||
		report.ReleaseID != receipt.ReleaseID {
		gateDeny(decision, "run_report_mismatch", "run report identity does not match receipt")
		return
	}
	if !report.Passed || !AllSuccessful(report.Probes) || len(report.Probes) != receipt.ProbeCount {
		gateDeny(decision, "run_report_not_successful", "run report is not fully successful")
	}
}

func verifyOptionalBaseline(decision *GateDecision, options GateOptions, receipt Receipt) {
	path := options.BaselinePath
	required := path != ""
	if path == "" {
		path = filepath.Join(filepath.Dir(options.ReceiptPath), FileBaselines)
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) && !required {
		return
	}
	history, err := LoadBaselineHistory(path)
	if err != nil {
		gateDeny(decision, "baseline_history_unreadable", err.Error())
		return
	}
	baseline, found := history.LatestAttempt(receipt.Service, receipt.Version, receipt.RunID)
	if !found || !baseline.Healthy || baseline.Version != receipt.Version || baseline.RunID != receipt.BaselineRunID {
		gateDeny(decision, "baseline_evidence_mismatch", "baseline history does not contain the healthy previous same-version attempt named by the receipt")
	}
}

func gateDeny(decision *GateDecision, code, detail string) {
	decision.Failures = append(decision.Failures, GateFailure{Code: code, Detail: detail})
	decision.Reasons = append(decision.Reasons, code+": "+detail)
}

func summarizeReceiptReasons(reasons []string) string {
	if len(reasons) == 0 {
		return "receipt was not issued as successful"
	}
	text := reasons[0]
	if len(reasons) > 1 {
		text = fmt.Sprintf("%s (and %d more)", text, len(reasons)-1)
	}
	return text
}
