package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lsafjasf/20261208/internal/cli"
	"github.com/lsafjasf/20261208/internal/manifest"
	"github.com/lsafjasf/20261208/internal/mock"
)

// runCLI executes the command with captured output and fails the test on
// error, returning the combined stdout buffer.
func runCLI(t *testing.T, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	err := cli.Run(context.Background(), args, &stdout, &stderr)
	if err != nil {
		t.Fatalf("cli %v failed: %v\nstderr:\n%s\nstdout:\n%s", args, err, stderr.String(), stdout.String())
	}
	return stdout.String()
}

func TestCLIEndToEndBatchFlow(t *testing.T) {
	root := t.TempDir()
	batchDir := filepath.Join(root, "testdata", "batches", "20261208")
	manifestDir := filepath.Join(root, "artifacts", "batches")
	evidenceDir := filepath.Join(root, "artifacts", "quarantine")
	storeDir := filepath.Join(root, "artifacts", "state", "store")
	batchID := mock.DefaultBatchID

	baseArgs := []string{
		"--root", root,
		"--batch-id", batchID,
		"--batch-dir", batchDir,
		"--manifest-dir", manifestDir,
		"--evidence-dir", evidenceDir,
		"--store-dir", storeDir,
		"--rules", filepath.Join(batchDir, mock.RulesFileName),
		"--fixes", filepath.Join(batchDir, mock.FixesFileName),
		"--retry", filepath.Join(batchDir, mock.RetryFileName),
		"--import", filepath.Join(batchDir, mock.ImportFileName),
	}

	out := runCLI(t, "mock", "--batch-dir", batchDir)
	if !strings.Contains(out, "reproduces:") || !strings.Contains(out, "duplicate PK FB-0001") {
		t.Fatalf("mock output missing reproduction note:\n%s", out)
	}

	out = runCLI(t, append([]string{"import"}, baseArgs...)...)
	for _, want := range []string{"replayed=false", "rows=8 committed=3 quarantined=5 rejected=0", "issue=encoding_invalid", "issue=duplicate_pk"} {
		if !strings.Contains(out, want) {
			t.Fatalf("import output missing %q:\n%s", want, out)
		}
	}

	// Second identical submission is replayed by the durable ledger.
	out = runCLI(t, append([]string{"import"}, baseArgs...)...)
	if !strings.Contains(out, "replayed=true") {
		t.Fatalf("second import must report replay:\n%s", out)
	}

	out = runCLI(t, append([]string{"repair"}, baseArgs...)...)
	for _, want := range []string{"retry_attempt=retry-", "origin L3", "-> retry L2", "origin L5", "-> retry L3", "5 failed item(s)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("repair output missing %q:\n%s", want, out)
		}
	}

	out = runCLI(t, append([]string{"retry"}, baseArgs...)...)
	if !strings.Contains(out, "rows=5 committed=5 quarantined=0") || !strings.Contains(out, "outcome=committed") {
		t.Fatalf("retry output unexpected:\n%s", out)
	}

	out = runCLI(t, append([]string{"verify"}, baseArgs...)...)
	if !strings.Contains(out, "verify OK") || !strings.Contains(out, "attempts=2 fixes=5 raw_evidence=5") {
		t.Fatalf("verify output unexpected:\n%s", out)
	}

	manifestPath := filepath.Join(manifestDir, batchID+".json")
	m, err := manifest.Verify(manifestPath, manifest.VerifyOptions{Root: root})
	if err != nil {
		t.Fatalf("manifest verify: %v", err)
	}
	if len(m.Fixes) != 5 {
		t.Fatalf("manifest fixes = %d, want 5", len(m.Fixes))
	}
	for _, fix := range m.Fixes {
		if fix.RetryOutcome != "committed" || fix.RetryRecordSHA != fix.FixedRecordSHA256 {
			t.Fatalf("fix %s not committed with matching checksum: %+v", fix.NewRowKey, fix)
		}
		if fix.NewAttemptID == fix.OriginAttemptID {
			t.Fatalf("retry reused origin attempt for %s", fix.OriginRowKey)
		}
	}

	entries, err := os.ReadDir(evidenceDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("evidence batch dirs = %d, want 1", len(entries))
	}
	rawFiles, _ := filepath.Glob(filepath.Join(evidenceDir, "*", "*", "*.raw"))
	if len(rawFiles) != 5 {
		t.Fatalf("raw evidence files = %d, want 5", len(rawFiles))
	}

	// The durable store must contain exactly the 8 unique PKs with no second
	// result from the replayed duplicate submission.
	recordsData, err := os.ReadFile(filepath.Join(storeDir, "records.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, pk := range []string{"FB-0001", "FB-0002", "FB-0003", "FB-0004", "FB-0005", "FB-0006", "FB-0007", "FB-0008"} {
		if !bytes.Contains(recordsData, []byte(`"primary_key": "`+pk+`"`)) {
			t.Fatalf("store records missing %s", pk)
		}
	}
	if strings.Count(string(recordsData), `"primary_key": "FB-0001"`) != 1 {
		t.Fatal("FB-0001 must appear exactly once in the unique PK index")
	}
}

func TestCLIUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := cli.Run(context.Background(), []string{"nope"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error for unknown command")
	}
}
