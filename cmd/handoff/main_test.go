package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"handoffcheck/internal/handoff"
)

func TestRunReportsBlockedExample(t *testing.T) {
	base := filepath.Join("..", "..", "examples")
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-scope", filepath.Join(base, "scope.json"),
		"-receipts", filepath.Join(base, "receipts.json"),
		"-replacements", filepath.Join(base, "replacements.json"),
		"-attachments", filepath.Join(base, "attachments.json"),
		"-now", "2026-12-08",
		"-quiet",
	}, &stdout, &stderr)
	if code != exitBlocked {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}

	var report handoff.Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("decode report: %v\n%s", err, stdout.String())
	}
	if report.OverallStatus != handoff.StatusEscalated || report.CanProceed {
		t.Fatalf("report status = %q, can_proceed = %t", report.OverallStatus, report.CanProceed)
	}
	if len(report.Items) != 10 {
		t.Fatalf("items = %d, want 10", len(report.Items))
	}
	if !findingsHaveCode(report.Warnings, handoff.CodeAttachmentMissing) {
		t.Fatalf("warnings = %+v, want mock attachment warning", report.Warnings)
	}
}

func TestRunRequiresAllInputs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-scope", "x.json"}, &stdout, &stderr); code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}
}

func findingsHaveCode(findings []handoff.Finding, code string) bool {
	for _, finding := range findings {
		if finding.Code == code {
			return true
		}
	}
	return false
}
