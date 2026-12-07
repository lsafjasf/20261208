package decisionchain

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestApplyActionAdjustmentAuditAndSaveRoundTrip(t *testing.T) {
	dataset := loadSeedDataset(t)
	actionBefore := dataset.Actions[0].DueAt
	linksBefore := len(dataset.Links)
	changesBefore := len(dataset.Changes)
	adjustmentsBefore := len(dataset.Adjustments)

	result, err := ApplyActionAdjustment(dataset, AdjustActionRequest{
		ID:         "ADJ-TEST-001",
		At:         "2026-12-08T10:00:00+08:00",
		Actor:      "测试员",
		ActionID:   "ACT-API-01",
		Field:      "dueAt",
		NewValue:   "2026-12-02T17:00:00+08:00",
		Reason:     "测试人工顺延",
		Basis:      "本地 mock 演练依据 EV-GRAY-05",
		EvidenceID: "EV-GRAY-05",
	}, fixedReportTime)
	if err != nil {
		t.Fatalf("ApplyActionAdjustment: %v", err)
	}
	if result.Adjustment.OldValue != actionBefore {
		t.Fatalf("old value = %q, want %q", result.Adjustment.OldValue, actionBefore)
	}
	if dataset.Actions[0].DueAt != "2026-12-02T17:00:00+08:00" {
		t.Fatalf("action dueAt not updated: %s", dataset.Actions[0].DueAt)
	}
	if len(dataset.Adjustments) != adjustmentsBefore+1 {
		t.Fatalf("adjustments = %d", len(dataset.Adjustments))
	}
	if len(dataset.Changes) != changesBefore+2 {
		t.Fatalf("changes = %d, want %d", len(dataset.Changes), changesBefore+2)
	}
	if len(dataset.Links) != linksBefore+1 || result.Link == nil || result.Link.ToID != "EV-GRAY-05" {
		t.Fatalf("evidence link not appended: links=%d result=%+v", len(dataset.Links), result.Link)
	}
	lastHistory := dataset.Actions[0].History[len(dataset.Actions[0].History)-1]
	if lastHistory.RefID != "ADJ-TEST-001" || lastHistory.Actor != "测试员" {
		t.Fatalf("action history not audited: %+v", lastHistory)
	}

	validation := Validate(dataset, fixedReportTime)
	if !validation.OK {
		t.Fatalf("adjusted dataset should remain valid: %+v", validation.Issues)
	}

	dir := t.TempDir()
	if err := SaveDataset(dir, dataset); err != nil {
		t.Fatalf("SaveDataset: %v", err)
	}
	reloaded, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir after save: %v", err)
	}
	reloadedValidation := Validate(reloaded, fixedReportTime)
	if !reloadedValidation.OK {
		t.Fatalf("reloaded adjusted dataset invalid: %+v", reloadedValidation.Issues)
	}
	if len(reloaded.Adjustments) != adjustmentsBefore+1 || len(reloaded.Links) != linksBefore+1 {
		t.Fatalf("saved counts not preserved: adj=%d links=%d", len(reloaded.Adjustments), len(reloaded.Links))
	}
}

func TestCLIAdjustWritesSeedCopyAndValidates(t *testing.T) {
	dir := copySeedData(t)
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"adjust", "action",
		"-dir", dir,
		"-id", "ADJ-CLI-001",
		"-at", "2026-12-08T10:30:00+08:00",
		"-actor", "周敏",
		"-action", "ACT-API-02",
		"-field", "dueBasis",
		"-value", "CLI 演练新依据：GR-03 批次；EV-APPROVAL-02",
		"-reason", "CLI 端到端人工调整演练",
		"-basis", "本地 mock；EV-APPROVAL-02",
		"-evidence", "EV-APPROVAL-02",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("adjust code=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var validateOut, validateErr bytes.Buffer
	code = Run([]string{"validate", "-dir", dir}, &validateOut, &validateErr)
	if code != 0 {
		t.Fatalf("validate adjusted copy code=%d stderr=%s stdout=%s", code, validateErr.String(), validateOut.String())
	}
	if !bytes.Contains(validateOut.Bytes(), []byte("决策链校验：通过")) {
		t.Fatalf("adjusted copy validation output unexpected: %s", validateOut.String())
	}

	adjustmentsRaw, err := os.ReadFile(filepath.Join(dir, "adjustments.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(adjustmentsRaw, []byte("ADJ-CLI-001")) {
		t.Fatal("adjustment was not persisted to adjustments.json")
	}
}

func copySeedData(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	entries, err := os.ReadDir(seedDataDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(seedDataDir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, entry.Name()), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
