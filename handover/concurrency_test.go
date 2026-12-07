package handover

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestConflictPairExactlyOneEffective(t *testing.T) {
	svc := newTestService(t)
	reqs := MockConflictRequests()
	outcomes := RunConcurrentApplies(svc, reqs)

	if len(outcomes) != 2 {
		t.Fatalf("结果数 = %d，期望 2", len(outcomes))
	}
	winners := 0
	conflicts := 0
	var winnerKey string
	for _, o := range outcomes {
		switch {
		case o.Winner:
			winners++
			winnerKey = o.Request.Key
		case IsConflict(o.Err):
			conflicts++
		default:
			t.Fatalf("key=%s 出现非预期错误: %v", o.Request.Key, o.Err)
		}
	}
	if winners != 1 || conflicts != 1 {
		t.Fatalf("并发裁决错误：winners=%d conflicts=%d", winners, conflicts)
	}
	cs, err := svc.Conflicts()
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 1 {
		t.Fatalf("conflicts.json 记录数 = %d，期望 1", len(cs))
	}
	ef, err := svc.EffectiveFile()
	if err != nil {
		t.Fatal(err)
	}
	recs := ef.Records[MockCourseID]
	if recs.HandoffID == "" || recs.Status != EffectiveActive {
		t.Fatalf("唯一有效记录异常: %+v", recs)
	}
	if recs.IdempotencyKey != winnerKey {
		t.Fatalf("生效记录键 %s 与胜方 %s 不一致", recs.IdempotencyKey, winnerKey)
	}
	hs, _ := svc.ListHandoffs()
	if len(hs) != 1 {
		t.Fatalf("handoffs.json 应有 1 张交接单，实际 %d", len(hs))
	}
}

func TestSameKeyConcurrentIsIdempotent(t *testing.T) {
	svc := newTestService(t)
	req := MockMainRequest()
	outcomes := RunConcurrentApplies(svc, []HandoffRequest{req, req, req})
	winners, replays := 0, 0
	ids := map[string]bool{}
	for _, o := range outcomes {
		if o.Err != nil {
			t.Fatalf("同键并发不应报错: %v", o.Err)
		}
		ids[o.Result.Handoff.ID] = true
		if o.Winner {
			winners++
		}
		if o.Result.Replayed {
			replays++
		}
	}
	if winners != 1 || replays != 2 {
		t.Fatalf("同键并发：winners=%d replays=%d，期望 1/2", winners, replays)
	}
	if len(ids) != 1 {
		t.Fatalf("并发重复申请产生了不同交接单: %v", ids)
	}
	hs, _ := svc.ListHandoffs()
	if len(hs) != 1 {
		t.Fatalf("交接单数量 = %d，期望 1", len(hs))
	}
}

// workerResult 是跨进程 worker 写出的结果。
type workerResult struct {
	OK        bool   `json:"ok"`
	HandoffID string `json:"handoff_id,omitempty"`
	Conflict  bool   `json:"conflict"`
	Error     string `json:"error,omitempty"`
}

// TestCrossProcessWorker 是被父测试重新拉起的测试二进制 worker：
// 仅在 HO_WORKER_MODE=1 时执行一次真实 Apply，模拟独立进程。
func TestCrossProcessWorker(t *testing.T) {
	if os.Getenv("HO_WORKER_MODE") != "1" {
		t.Skip("cross-process worker only")
	}
	dir := os.Getenv("HO_WORKER_STORE")
	resultPath := os.Getenv("HO_WORKER_RESULT")
	var req HandoffRequest
	if err := json.Unmarshal([]byte(os.Getenv("HO_WORKER_REQUEST")), &req); err != nil {
		writeWorkerResult(t, resultPath, workerResult{Error: "bad request: " + err.Error()})
		t.Fatal(err)
	}
	svc, err := NewService(dir)
	if err != nil {
		writeWorkerResult(t, resultPath, workerResult{Error: err.Error()})
		t.Fatal(err)
	}
	res, err := svc.Apply(req)
	out := workerResult{}
	if err != nil {
		out.Error = err.Error()
		out.Conflict = IsConflict(err)
	} else {
		out.OK = true
		out.HandoffID = res.Handoff.ID
	}
	writeWorkerResult(t, resultPath, out)
}

func writeWorkerResult(t *testing.T, path string, out workerResult) {
	t.Helper()
	raw, _ := json.Marshal(out)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("写 worker 结果: %v", err)
	}
}

// TestCrossProcessSingleEffective 拉起两个独立测试进程，对同一 JSON 存储目录
// 并发提交一对冲突任务，验证 flock + 唯一记录保证仅一个进程生效。
func TestCrossProcessSingleEffective(t *testing.T) {
	if testing.Short() {
		t.Skip("skip cross-process test in -short mode")
	}
	dir := t.TempDir()
	reqs := MockConflictRequests()

	type proc struct {
		resultPath string
		cmd        *exec.Cmd
		stdout     bytes.Buffer
		stderr     bytes.Buffer
	}
	procs := make([]*proc, 2)
	for i := 0; i < 2; i++ {
		reqRaw, err := json.Marshal(reqs[i])
		if err != nil {
			t.Fatal(err)
		}
		resultPath := filepath.Join(t.TempDir(), "worker-result.json")
		cmd := exec.Command(os.Args[0], "-test.run=^TestCrossProcessWorker$", "-test.count=1")
		cmd.Env = append(os.Environ(),
			"HO_WORKER_MODE=1",
			"HO_WORKER_STORE="+dir,
			"HO_WORKER_RESULT="+resultPath,
			"HO_WORKER_REQUEST="+string(reqRaw),
		)
		p := &proc{resultPath: resultPath, cmd: cmd}
		cmd.Stdout = &p.stdout
		cmd.Stderr = &p.stderr
		procs[i] = p
	}
	for _, p := range procs {
		if err := p.cmd.Start(); err != nil {
			t.Fatalf("启动 worker 进程: %v\n%s", err, p.stderr.String())
		}
	}
	done := make(chan error, 2)
	for _, p := range procs {
		go func(p *proc) { done <- p.cmd.Wait() }(p)
	}
	deadline := time.After(60 * time.Second)
	for i := 0; i < 2; i++ {
		select {
		case err := <-done:
			if err != nil {
				for _, p := range procs {
					t.Logf("worker stdout:\n%s\nstderr:\n%s", p.stdout.String(), p.stderr.String())
				}
				t.Fatalf("worker 进程退出错误: %v", err)
			}
		case <-deadline:
			t.Fatal("跨进程 worker 超时")
		}
	}

	var results []workerResult
	for _, p := range procs {
		raw, err := os.ReadFile(p.resultPath)
		if err != nil {
			t.Fatalf("读取 worker 结果: %v\nstderr: %s", err, p.stderr.String())
		}
		var wr workerResult
		if err := json.Unmarshal(raw, &wr); err != nil {
			t.Fatal(err)
		}
		results = append(results, wr)
	}
	okN, conflictN := 0, 0
	for _, r := range results {
		switch {
		case r.OK && r.HandoffID != "":
			okN++
		case r.Conflict:
			conflictN++
		default:
			t.Fatalf("worker 结果异常: %+v", r)
		}
	}
	if okN != 1 || conflictN != 1 {
		t.Fatalf("跨进程裁决：生效进程=%d 冲突进程=%d，期望 1/1（results=%+v）", okN, conflictN, results)
	}

	svc, err := NewService(dir)
	if err != nil {
		t.Fatal(err)
	}
	ef, _ := svc.EffectiveFile()
	rec := ef.Records[MockCourseID]
	if rec.HandoffID == "" || rec.Status != EffectiveActive {
		t.Fatalf("跨进程后唯一记录异常: %+v", rec)
	}
	cs, _ := svc.Conflicts()
	if len(cs) != 1 {
		t.Fatalf("跨进程冲突记录数 = %d，期望 1", len(cs))
	}
	hs, _ := svc.ListHandoffs()
	if len(hs) != 1 {
		t.Fatalf("跨进程后交接单数 = %d，期望 1", len(hs))
	}
}
