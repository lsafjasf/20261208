package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"policyreview/internal/cli"
	"policyreview/internal/store"
)

func TestDrillCommandWritesAllJSONDocuments(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"policyreview", "drill", "-dir", dir}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "[PASS] closed_issues_are_not_recounted") {
		t.Fatalf("drill output missing lifecycle check:\n%s", stdout.String())
	}
	destination := store.New(dir)
	bundle, err := destination.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Workspace.Scans) != 3 {
		t.Fatalf("scans = %d, want 3", len(bundle.Workspace.Scans))
	}
	if _, err := destination.Load(); err != nil {
		t.Fatalf("reload after drill failed: %v", err)
	}
}
