package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestApplyAutomaticSubset(t *testing.T) {
	sc := BuiltinScenario()
	plan := BuildPlan(&sc)
	migrated, err := ApplyAutomaticSubset(&sc, plan, "run-test", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(migrated.Records.Rows) != 8 {
		t.Fatalf("rows = %d, want 8", len(migrated.Records.Rows))
	}
	first := migrated.Records.Rows[0]
	if first["order_key"] != 1001 {
		t.Errorf("order_key = %v, want 1001", first["order_key"])
	}
	if _, ok := first["order_id"]; ok {
		t.Error("old order_id must be renamed away")
	}
	if first["customer_comment"] != "发票抬头：上海示例公司" {
		t.Errorf("customer_comment = %v", first["customer_comment"])
	}
	if _, ok := first["customer_note"]; ok {
		t.Error("old customer_note must be renamed away")
	}
	if _, ok := first["channel"]; ok {
		t.Error("optional new channel must stay absent; no default may be injected")
	}
	amount := migrated.Records.Rows[3]["amount_cents"]
	if wide, ok := amount.(int64); !ok || wide != 2147483647 {
		t.Errorf("widened amount = %#v, want int64(2147483647)", amount)
	}
	if migrated.Records.Rows[6]["status"] != "refunded" {
		t.Error("blocked enum value must pass through untouched")
	}
	if migrated.Records.Rows[1]["mixed_signal"] != "beta" {
		t.Error("blocked mixed_signal values must pass through untouched")
	}
	if _, ok := migrated.Records.Rows[5]["mixed_signal"].(map[string]any); !ok {
		t.Error("mixed object value must be preserved")
	}
	if migrated.Records.Rows[0]["archived_at"] != "2026-11-01T08:00:00Z" {
		t.Error("deleted field must remain in the automatic-subset records")
	}
	if migrated.Records.Rows[0]["deprecated_flag"] != true {
		t.Error("no-impact deleted field must remain in records")
	}
	if len(migrated.AppliedMappingIDs) != 5 || len(migrated.UnresolvedFieldIDs) != 4 {
		t.Errorf("id lists wrong: applied=%v unresolved=%v", migrated.AppliedMappingIDs, migrated.UnresolvedFieldIDs)
	}
}

func TestDemoRollbackEndToEnd(t *testing.T) {
	root := filepath.Join(t.TempDir(), "artifacts")
	evidence, basis, err := RunDemo(root)
	if err != nil {
		t.Fatalf("RunDemo: %v", err)
	}
	if evidence.Command != "demo" || evidence.GoDirective != GoDirective || !evidence.StandardLibraryOnly {
		t.Fatalf("evidence header wrong: %+v", evidence)
	}
	if evidence.Plan.Summary.AutoMigratable != 5 || evidence.Plan.Summary.Blockers != 3 {
		t.Fatal("demo plan counts wrong")
	}

	for _, path := range []string{
		filepath.Join(root, "schema_mapping.json"),
		filepath.Join(root, "rollback_basis.json"),
		filepath.Join(root, "state", "current_records.json"),
		filepath.Join(root, "state", "migrated_records.json"),
		filepath.Join(root, "runs", "index.jsonl"),
		filepath.Join(root, "runs", evidence.RunID+".json"),
		basis.BeforeSnapshotPath,
		filepath.Join(root, "rollback", basis.RunID, "rollback_basis.json"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected artifact %s: %v", path, err)
		}
	}

	entries, err := ReadIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Kind != "demo" {
		t.Fatalf("index entries = %+v", entries)
	}
	hash, size, err := SHA256File(filepath.Join(root, "runs", entries[0].File))
	if err != nil {
		t.Fatal(err)
	}
	if hash != entries[0].SHA256 || size <= 0 {
		t.Fatal("index hash does not match run evidence file")
	}

	rollbackEvidence, err := RunRollback(root, "")
	if err != nil {
		t.Fatalf("RunRollback: %v", err)
	}
	if rollbackEvidence.Command != "rollback" || rollbackEvidence.ScenarioSource != "rollback-of-"+evidence.RunID {
		t.Fatalf("rollback evidence header wrong: %+v", rollbackEvidence)
	}
	if rollbackEvidence.Inputs != nil {
		t.Error("rollback evidence must record null inputs")
	}
	if rollbackEvidence.Plan.Summary.TotalStructuralMappings != 0 {
		t.Error("rollback evidence must carry an empty plan")
	}
	if !strings.Contains(rollbackEvidence.Message, "快照哈希校验通过") {
		t.Errorf("rollback message = %q", rollbackEvidence.Message)
	}

	restored, err := os.ReadFile(filepath.Join(root, "state", "restored_records.json"))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := os.ReadFile(basis.BeforeSnapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(restored) != string(snapshot) {
		t.Error("restored records differ from before snapshot")
	}
	current, err := os.ReadFile(filepath.Join(root, "state", "current_records.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(current) != string(snapshot) {
		t.Error("current records were not restored from snapshot")
	}

	entries, err = ReadIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[1].Kind != "rollback" {
		t.Fatalf("index after rollback = %+v", entries)
	}
	if err := RunVerify(root); err != nil {
		t.Fatalf("RunVerify: %v", err)
	}

	var rollbackDoc RunEvidence
	rbData, err := os.ReadFile(filepath.Join(root, "runs", rollbackEvidence.RunID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rbData, &rollbackDoc); err != nil {
		t.Fatal(err)
	}
	if rollbackDoc.Rollback.RunID != evidence.RunID {
		t.Errorf("embedded basis run = %s, want %s", rollbackDoc.Rollback.RunID, evidence.RunID)
	}
}

func TestRollbackMissingBasisErrors(t *testing.T) {
	root := filepath.Join(t.TempDir(), "artifacts")
	if _, err := RunRollback(root, "does-not-exist"); err == nil {
		t.Fatal("expected error when basis is missing")
	}
}

func TestCLIDemoRollbackVerify(t *testing.T) {
	root := filepath.Join(t.TempDir(), "artifacts")
	if err := runCLI([]string{"demo", "--root", root}); err != nil {
		t.Fatalf("CLI demo: %v", err)
	}
	if err := runCLI([]string{"rollback", "--root", root}); err != nil {
		t.Fatalf("CLI rollback: %v", err)
	}
	if err := runCLI([]string{"verify", "--root", root}); err != nil {
		t.Fatalf("CLI verify: %v", err)
	}
	if err := runCLI([]string{"frobnicate"}); err == nil {
		t.Fatal("unknown command should error")
	}
}
