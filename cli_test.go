package decisionchain

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLISeedCommandsAndArtifacts(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"validate", "-dir", seedDataDir}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("validate code=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "决策链校验：通过") {
		t.Fatalf("unexpected validate text: %s", stdout.String())
	}

	outputDir := t.TempDir()
	commands := []struct {
		name string
		args []string
		file string
	}{
		{"validate", []string{"validate", "-dir", seedDataDir, "-out", filepath.Join(outputDir, "validation.json")}, "validation.json"},
		{"report", []string{"report", "-dir", seedDataDir, "-out", filepath.Join(outputDir, "report.json")}, "report.json"},
		{"mock", []string{"mock", "overlap", "-dir", seedDataDir, "-out", filepath.Join(outputDir, "overlap-drill.json")}, "overlap-drill.json"},
		{"impact", []string{"impact", "-dir", seedDataDir, "-decision", "DEC-FREEZE-01", "-out", filepath.Join(outputDir, "impact.json")}, "impact.json"},
		{"minutes", []string{"minutes", "-dir", seedDataDir, "-out", filepath.Join(outputDir, "minutes.md")}, "minutes.md"},
	}
	for _, command := range commands {
		var commandStdout, commandStderr bytes.Buffer
		code := Run(command.args, &commandStdout, &commandStderr)
		if code != 0 {
			t.Fatalf("%s code=%d stderr=%s stdout=%s", command.name, code, commandStderr.String(), commandStdout.String())
		}
		path := filepath.Join(outputDir, command.file)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s output missing: %v", command.name, err)
		}
		if len(raw) == 0 {
			t.Fatalf("%s output is empty", command.name)
		}
	}

	validationRaw, err := os.ReadFile(filepath.Join(outputDir, "validation.json"))
	if err != nil {
		t.Fatal(err)
	}
	var validation ValidationReport
	if err := json.Unmarshal(validationRaw, &validation); err != nil {
		t.Fatal(err)
	}
	if !validation.OK || validation.IssueCount != 0 {
		t.Fatalf("written validation not clean: %+v", validation.Issues)
	}

	mockRaw, err := os.ReadFile(filepath.Join(outputDir, "overlap-drill.json"))
	if err != nil {
		t.Fatal(err)
	}
	var drill OverlapDrill
	if err := json.Unmarshal(mockRaw, &drill); err != nil {
		t.Fatal(err)
	}
	if drill.Summary.FailedAssertions != 0 || len(drill.Cases) != 3 {
		t.Fatalf("unexpected drill summary: %+v", drill.Summary)
	}

	minutesRaw, err := os.ReadFile(filepath.Join(outputDir, "minutes.md"))
	if err != nil {
		t.Fatal(err)
	}
	minutes := string(minutesRaw)
	for _, wanted := range []string{"DEC-FREEZE-01", "U-DISC-05", "REV-20261208T090000-0063", "人工调整审计"} {
		if !strings.Contains(minutes, wanted) {
			t.Fatalf("minutes missing %s", wanted)
		}
	}
}

func TestCLIUsageAndUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run(nil, &stdout, &stderr); code != 2 {
		t.Fatalf("no args code=%d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "decisionchain") {
		t.Fatalf("usage should be written to stderr: %s", stderr.String())
	}
	var out, errOut bytes.Buffer
	if code := Run([]string{"unknown"}, &out, &errOut); code != 2 {
		t.Fatalf("unknown command code=%d, want 2", code)
	}
}
