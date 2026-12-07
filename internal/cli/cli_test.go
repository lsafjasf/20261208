package cli_test

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"archiveentity/internal/candidates"
	"archiveentity/internal/cli"
	"archiveentity/internal/model"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := cli.Run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestCLIReplayMergeSplitVerify(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.json")
	if code, _, errs := runCLI(t, "--data", path, "init"); code != 0 {
		t.Fatalf("init code=%d err=%s", code, errs)
	}
	code, out, errs := runCLI(t, "--data", path, "replay")
	if code != 0 || !strings.Contains(out, "13 independent entities") {
		t.Fatalf("replay code=%d out=%s err=%s", code, out, errs)
	}

	code, out, errs = runCLI(t, "--data", path, "candidates", "--kind", "person", "--name", "李伟", "--json")
	if code != 0 {
		t.Fatalf("candidates failed: %s", errs)
	}
	var cs []candidates.Candidate
	if err := json.Unmarshal([]byte(out), &cs); err != nil {
		t.Fatalf("candidate json: %v\n%s", err, out)
	}
	if len(cs) == 0 || !cs[0].Hint {
		t.Fatalf("bad candidates: %+v", cs)
	}

	code, out, errs = runCLI(t, "--data", path, "merge",
		"ent-r-liwei-1912-teacher", "ent-r-liwei-1914-roster",
		"--id", "ent-cli-merged",
		"--label", "李伟（合并待考）",
		"--basis", "同源同上下文同时间",
		"--cite", "record:r-liwei-1912-teacher",
		"--cite", "record:r-liwei-1914-roster",
		"--json")
	if code != 0 {
		t.Fatalf("merge failed: %s", errs)
	}
	var view model.EntityView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("merge json: %v", err)
	}
	if len(view.Members) != 2 || len(view.Timeline) != 2 {
		t.Fatalf("merge expanded members=%d timeline=%d", len(view.Members), len(view.Timeline))
	}

	code, out, errs = runCLI(t, "--data", path, "split", "ent-cli-merged", "--restore",
		"--basis", "撤销合并",
		"--cite", "record:r-liwei-1912-teacher",
		"--cite", "record:r-liwei-1914-roster", "--json")
	if code != 0 {
		t.Fatalf("split failed: %s", errs)
	}
	var restored map[string]any
	if err := json.Unmarshal([]byte(out), &restored); err != nil {
		t.Fatalf("split json: %v", err)
	}
	views, _ := restored["restored"].([]any)
	if len(views) != 2 {
		t.Fatalf("restored views=%d", len(views))
	}

	code, out, errs = runCLI(t, "--data", path, "verify", "--json")
	if code != 0 {
		t.Fatalf("verify failed: %s", errs)
	}
	var vr map[string]any
	if err := json.Unmarshal([]byte(out), &vr); err != nil {
		t.Fatalf("verify json: %v", err)
	}
	if vr["ok"] != true {
		t.Fatalf("verify result=%v", vr)
	}
}

func TestCLIRejectsUntraceableMerge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.json")
	if code, _, _ := runCLI(t, "--data", path, "replay"); code != 0 {
		t.Fatal("replay failed")
	}
	code, _, errs := runCLI(t, "--data", path, "merge",
		"ent-r-liwei-1912-teacher", "ent-r-liwei-1914-roster",
		"--basis", "guess",
		"--cite", "record:missing")
	if code == 0 || !strings.Contains(errs, "cannot be traced") {
		t.Fatalf("expected traceability error, code=%d err=%s", code, errs)
	}
}

func TestCLIReplayIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.json")
	if code, _, _ := runCLI(t, "--data", path, "replay"); code != 0 {
		t.Fatal("first replay")
	}
	code, out, errs := runCLI(t, "--data", path, "replay")
	if code != 0 || !strings.Contains(out, "already replayed") {
		t.Fatalf("second replay code=%d out=%s err=%s", code, out, errs)
	}
}
