package coursecover

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// copySeedData copies the JSON seed files into a fresh temp directory so
// mutation tests never touch the committed data/.
func copySeedData(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	entries, err := os.ReadDir("data")
	if err != nil {
		t.Fatalf("read data dir: %v", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join("data", e.Name()))
		if err != nil {
			t.Fatalf("read seed %s: %v", e.Name(), err)
		}
		if err := os.WriteFile(filepath.Join(dst, e.Name()), data, 0o644); err != nil {
			t.Fatalf("write %s: %v", e.Name(), err)
		}
	}
	return dst
}

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestStoreMutationRoundTrip(t *testing.T) {
	dir := copySeedData(t)
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	if err := store.AddExemption(Exemption{
		ObjectiveID: "OBJ-01", ObjectiveVersion: "v2", Teacher: "T",
		Reason: "round-trip", CreatedAt: "2026-12-08T00:00:00+08:00",
	}); err != nil {
		t.Fatalf("AddExemption: %v", err)
	}
	if _, err := store.RetargetRef("ACT-07", ParseKey("OBJ-05@v1"), ParseKey("OBJ-05@v2")); err != nil {
		t.Fatalf("RetargetRef: %v", err)
	}
	if _, err := store.Retire("ACT-06"); err != nil {
		t.Fatalf("Retire: %v", err)
	}
	cands := GenerateCandidates(store.Dataset(), fixedNow)
	wantCandidates := len(cands)
	store.Candidates = cands
	if err := store.SaveCandidates(fixedNow.Format("2006-01-02T15:04:05Z")); err != nil {
		t.Fatalf("SaveCandidates: %v", err)
	}
	if err := store.AddRevision(RevisionBasis{
		Date: "2026-12-08", Type: "retarget", Teacher: "T",
		Summary: "round-trip revision", Basis: "unit test basis",
		Changes: []RevisionChange{{Kind: "retarget", ActivityID: "ACT-07"}},
	}); err != nil {
		t.Fatalf("AddRevision: %v", err)
	}

	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if len(reopened.Exemptions) != 2 || reopened.Exemptions[1].ID != "EXM-002" {
		t.Errorf("exemptions not persisted: %+v", reopened.Exemptions)
	}
	reopenedDS := reopened.Dataset()
	act07, ok := reopenedDS.ActivityByID("ACT-07")
	if !ok {
		t.Fatal("ACT-07 missing after reopen")
	}
	found := false
	for _, r := range act07.ObjectiveRefs {
		if r.Key().String() == "OBJ-05@v2" {
			found = true
		}
		if r.Key().String() == "OBJ-05@v1" {
			t.Error("stale OBJ-05@v1 ref still present after retarget")
		}
	}
	if !found {
		t.Error("ACT-07 does not carry OBJ-05@v2 after reopen")
	}
	act06, _ := reopenedDS.ActivityByID("ACT-06")
	if act06.Status != "retired" {
		t.Errorf("ACT-06 status = %q, want retired", act06.Status)
	}
	if len(reopened.Revisions) != 3 || reopened.Revisions[2].ID != "REV-003" {
		t.Errorf("revisions not persisted: %+v", reopened.Revisions)
	}
	if len(reopened.Candidates) != wantCandidates {
		t.Errorf("candidates not persisted: got %d want %d", len(reopened.Candidates), wantCandidates)
	}

	// Adopt a candidate through the store and verify a new ACT id is assigned.
	newAct, err := reopened.AdoptCandidate(reopened.Candidates[0])
	if err != nil {
		t.Fatalf("AdoptCandidate: %v", err)
	}
	if newAct.ID != "ACT-08" || len(newAct.ObjectiveRefs) != 1 ||
		!newAct.ObjectiveRefs[0].Key().Equal(reopened.Candidates[0].ObjectiveKey()) {
		t.Errorf("adopted activity wrong: %+v", newAct)
	}
}

func TestCLIFullRemediationLoop(t *testing.T) {
	dir := copySeedData(t)

	code, _, stderr := runCLI(t, "verify", "-dir", dir)
	if code != 1 {
		t.Fatalf("seed verify code = %d, want 1 (stderr: %s)", code, stderr)
	}

	code, _, stderr = runCLI(t, "exempt", "add", "-dir", dir,
		"-objective", "OBJ-03", "-teacher", "陈默",
		"-reason", "证据补录中，登记豁免但保留缺口", "-basis", "REV-TEST")
	if code != 0 {
		t.Fatalf("exempt add code=%d stderr=%s", code, stderr)
	}
	code, _, stderr = runCLI(t, "revise", "retarget", "-dir", dir,
		"-activity", "ACT-07", "-from", "OBJ-05@v1", "-to", "OBJ-05@v2",
		"-teacher", "王衡", "-basis", "测试修订依据：共享活动逐项换版")
	if code != 0 {
		t.Fatalf("revise retarget code=%d stderr=%s", code, stderr)
	}
	code, _, stderr = runCLI(t, "revise", "retire", "-dir", dir,
		"-activity", "ACT-06", "-teacher", "周敏", "-basis", "旧目标已并入 OBJ-05")
	if code != 0 {
		t.Fatalf("revise retire code=%d stderr=%s", code, stderr)
	}

	code, stdout, stderr := runCLI(t, "verify", "-dir", dir)
	if code != 0 {
		t.Fatalf("remediated verify code=%d, want 0\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "VERIFY_RESULT=PASS") {
		t.Errorf("verify output missing PASS marker:\n%s", stdout)
	}

	matrixPath := filepath.Join(dir, "matrix.json")
	code, _, stderr = runCLI(t, "matrix", "-dir", dir, "-out", matrixPath)
	if code != 0 {
		t.Fatalf("matrix -out code=%d stderr=%s", code, stderr)
	}
	var report Report
	data, err := os.ReadFile(matrixPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	if !report.Gate.OK || report.Summary.Blocking != 0 {
		t.Errorf("remediated report gate=%+v summary=%+v", report.Gate, report.Summary)
	}
	// Raw gaps are still visible even after the PASS.
	if report.Summary.MissingCount != 2 || report.Summary.ConflictCount != 2 || report.Summary.ExtraCount != 0 {
		t.Errorf("raw lists should retain exempted/acknowledged items: %+v", report.Summary)
	}
}

func TestCLIMockAndCompare(t *testing.T) {
	dir := copySeedData(t)
	code, stdout, stderr := runCLI(t, "mock", "candidates", "-dir", dir)
	if code != 0 {
		t.Fatalf("mock code=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "CAND-OBJ-05-1") {
		t.Errorf("mock stdout missing candidate:\n%s", stdout)
	}
	if _, err := os.Stat(filepath.Join(dir, "activity-candidates.json")); err != nil {
		t.Fatalf("candidates file not written: %v", err)
	}

	cmpPath := filepath.Join(dir, "compare.json")
	code, _, stderr = runCLI(t, "compare", "-dir", dir, "-out", cmpPath)
	if code != 0 {
		t.Fatalf("compare code=%d stderr=%s", code, stderr)
	}
	var cmp CompareReport
	data, _ := os.ReadFile(cmpPath)
	if err := json.Unmarshal(data, &cmp); err != nil {
		t.Fatal(err)
	}
	if cmp.FalseCompleteCount != 3 {
		t.Errorf("CLI compare FalseCompleteCount=%d, want 3", cmp.FalseCompleteCount)
	}
}

func TestCLIImpactPreview(t *testing.T) {
	dir := copySeedData(t)
	outPath := filepath.Join(dir, "impact.json")
	code, _, stderr := runCLI(t, "impact", "-dir", dir, "-activity", "ACT-07",
		"-from", "OBJ-05@v1", "-to", "OBJ-05@v2", "-out", outPath)
	if code != 0 {
		t.Fatalf("impact code=%d stderr=%s", code, stderr)
	}
	var in ImpactReport
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &in); err != nil {
		t.Fatal(err)
	}
	if !in.Shared || len(in.OtherObjectives) != 1 || in.OtherObjectives[0].String() != "OBJ-04@v2" {
		t.Errorf("impact fan-out wrong: shared=%v others=%v", in.Shared, in.OtherObjectives)
	}
}

func TestCLIUsageAndExitCodes(t *testing.T) {
	if code, _, _ := runCLI(t); code != 2 {
		t.Errorf("no args code = %d, want 2", code)
	}
	if code, stdout, _ := runCLI(t, "help"); code != 0 || !strings.Contains(stdout, "coursecover") {
		t.Errorf("help code=%d stdout=%q", code, stdout)
	}
	if code, _, _ := runCLI(t, "bogus"); code != 2 {
		t.Errorf("unknown command code = %d, want 2", code)
	}
	if code, _, stderr := runCLI(t, "matrix", "-dir", "data", "-mode", "nope"); code != 1 {
		t.Errorf("bad mode code = %d, want 1; stderr=%s", code, stderr)
	}
}
