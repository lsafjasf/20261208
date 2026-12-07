package manifest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lsafjasf/20261208/internal/manifest"
	"github.com/lsafjasf/20261208/internal/model"
)

func TestManifestSealVerifyAndTamperDetection(t *testing.T) {
	root := t.TempDir()

	importFile := filepath.Join(root, "import.csv")
	importBytes := []byte("id,name\nFB-1,正常\n")
	if err := os.WriteFile(importFile, importBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	evidence := filepath.Join(root, "ev", "L3.raw")
	if err := os.MkdirAll(filepath.Dir(evidence), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte("FB-2,\xc4\xe3\xba\xc3\n")
	if err := os.WriteFile(evidence, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	m := manifest.New("batch-test", "rules-v1", "id")
	now := time.Now()
	m.Attempts = []*model.BatchResult{{
		BatchID: "batch-test", AttemptID: "import-abc", Purpose: model.PurposeImport,
		RuleVersion: "rules-v1", SourceSHA256: model.SHA256Hex(importBytes),
		StartedAt: now, FinishedAt: now,
		RowResults: []model.RowResult{
			{RowKey: "batch-test/import-abc/L2", LineNo: 2, Outcome: model.OutcomeCommitted, PrimaryKey: "FB-1",
				RecordSHA256: model.RecordSHA256([]string{"id", "name"}, []string{"FB-1", "正常"})},
			{RowKey: "batch-test/import-abc/L3", LineNo: 3, Outcome: model.OutcomeQuarantined,
				RawSHA256: model.SHA256Hex(raw), EvidencePath: "ev/L3.raw"},
		},
	}}
	m.Source.ImportFile = "import.csv"
	m.Source.ImportSHA256 = model.SHA256Hex(importBytes)
	m.Checksums.RawEvidence["ev/L3.raw"] = model.SHA256Hex(raw)

	manifestPath := filepath.Join(root, "artifacts", "batches", "batch-test.json")
	if err := m.Save(manifestPath); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if m.Checksums.ManifestSHA == "" {
		t.Fatal("seal not populated")
	}

	verified, err := manifest.Verify(manifestPath, manifest.VerifyOptions{Root: root})
	if err != nil {
		t.Fatalf("Verify on intact manifest: %v", err)
	}
	if verified.BatchID != "batch-test" || len(verified.Attempts) != 1 {
		t.Fatalf("unexpected verified manifest: %+v", verified)
	}

	if err := os.WriteFile(importFile, []byte("id,name\nFB-1,TAMPERED\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := manifest.Verify(manifestPath, manifest.VerifyOptions{Root: root}); err == nil {
		t.Fatal("expected checksum failure after tampering import.csv")
	}

	if err := os.WriteFile(importFile, importBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(body), `"outcome": "committed"`, `"outcome": "rejected"`, 1)
	if err := os.WriteFile(manifestPath, []byte(tampered), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := manifest.Verify(manifestPath, manifest.VerifyOptions{Root: root}); err == nil {
		t.Fatal("expected seal failure after manifest body tampering")
	}
}

func TestManifestUpsertAttemptIsIdempotent(t *testing.T) {
	m := manifest.New("b", "v1", "id")
	r1 := &model.BatchResult{AttemptID: "a1", Purpose: model.PurposeImport, Committed: 1}
	r1b := &model.BatchResult{AttemptID: "a1", Purpose: model.PurposeImport, Committed: 2}
	r2 := &model.BatchResult{AttemptID: "r1", Purpose: model.PurposeRetry, Committed: 5}
	m.UpsertAttempt(r1)
	m.UpsertAttempt(r1b)
	m.UpsertAttempt(r2)
	if len(m.Attempts) != 2 {
		t.Fatalf("attempts = %d, want 2 (same attempt upserted)", len(m.Attempts))
	}
	if m.Attempts[0].Committed != 2 {
		t.Fatalf("upsert did not replace attempt: %+v", m.Attempts[0])
	}
}
