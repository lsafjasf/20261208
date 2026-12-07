package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"decisionledger/internal/cli"
	"decisionledger/internal/store"
)

func TestDemoWritesSeparateFilesAndStatusReadsThem(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := cli.Run([]string{"demo", "-dir", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("demo 退出码 %d: %s", code, stderr.String())
	}
	for _, name := range []string{
		store.TopicsName, store.MeetingsName, store.DisputesName,
		store.ProposalsName, store.TasksName, store.ActionChangesName,
		store.ReportName,
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("缺少产物 %s: %v", name, err)
		}
	}
	stdout.Reset()
	stderr.Reset()
	if code := cli.Run([]string{"status", "-dir", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("status 退出码 %d: %s", code, stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("TPV-STDLIB-API-V2")) {
		t.Fatalf("status 未显示续会版本: %s", stdout.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("stale_completed")) {
		t.Fatalf("status 未显示撤回后的任务状态: %s", stdout.String())
	}
}

func TestReopenCommandWithoutBasisFails(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := cli.Run([]string{"demo", "-dir", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("demo 失败: %s", stderr.String())
	}
	// demo 已重开一次，因此这里同时验证“无依据”先于状态检查报错。
	code := cli.Run([]string{
		"reopen", "-dir", dir, "-topic", "TOPIC-STDLIB-API",
		"-version", "TPV-STDLIB-API-V1", "-actor", "审计员", "-reason", "复核",
		"-basis", "",
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("缺依据重开应失败，退出码 %d", code)
	}
	if !bytes.Contains(stderr.Bytes(), []byte("重开需要")) {
		t.Fatalf("缺少清晰的缺少参数提示: %s", stderr.String())
	}
}
