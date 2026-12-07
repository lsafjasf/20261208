package handover

import (
	"bytes"
	"strings"
	"testing"
)

func TestCLIDemoEndToEnd(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := RunCLI([]string{"demo", "-store", t.TempDir()}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("demo 退出码 = %d，stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	out := stdout.String()
	markers := []string{
		"本地 mock 注入冲突交接任务",
		"并发交接只允许一个请求生效",
		"同一幂等键重复交接",
		"Complete 被阻塞",
		"操作超出允许范围", // 越权确认被拒的 PASS 行
		"按职责拆开处理",
		"回执",
		"权限按固定顺序回收",
		"已自动退回原负责人",
		"演示完成",
		"effective-handoff.json",
		"permission-revocations.json",
	}
	for _, m := range markers {
		if !strings.Contains(out, m) {
			t.Errorf("demo 输出缺少标记 %q", m)
		}
	}
	if strings.Contains(out, "===== 步骤") == false {
		t.Error("demo 缺少步骤分段")
	}
}

func TestCLIApplyStatusConflictCommands(t *testing.T) {
	dir := t.TempDir()
	var out, errOut bytes.Buffer

	code := RunCLI([]string{"apply", "-store", dir, "-key", "cli-test-1"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("apply 退出码 %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "交接已生效") || !strings.Contains(out.String(), "职责泳道") {
		t.Fatalf("apply 输出异常:\n%s", out.String())
	}

	svc, err := NewService(dir)
	if err != nil {
		t.Fatal(err)
	}
	hs, _ := svc.ListHandoffs()
	if len(hs) != 1 {
		t.Fatalf("交接单数 = %d", len(hs))
	}
	hid := hs[0].ID

	out.Reset()
	code = RunCLI([]string{"status", "-store", dir, "-handoff", hid}, &out, &errOut)
	if code != 0 || !strings.Contains(out.String(), "HO-") {
		t.Fatalf("status 失败 code=%d err=%s out=%s", code, errOut.String(), out.String())
	}

	out.Reset()
	code = RunCLI([]string{"list", "-store", dir}, &out, &errOut)
	if code != 0 || !strings.Contains(out.String(), hid) {
		t.Fatalf("list 失败 code=%d err=%s", code, errOut.String())
	}

	// 冲突命令在全新目录中独立裁决 mock 冲突对。
	conflictDir := t.TempDir()
	out.Reset()
	errOut.Reset()
	code = RunCLI([]string{"conflict", "-store", conflictDir}, &out, &errOut)
	if code != 0 {
		t.Fatalf("conflict 退出码 %d: %s\n%s", code, errOut.String(), out.String())
	}
	if !strings.Contains(out.String(), "[生效]") || !strings.Contains(out.String(), "[冲突]") {
		t.Fatalf("conflict 输出缺少裁决标记:\n%s", out.String())
	}
}

func TestCLIHelpAndUnknownCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := RunCLI([]string{"help"}, &out, &errOut); code != 0 {
		t.Fatalf("help code=%d", code)
	}
	if !strings.Contains(out.String(), "demo") || !strings.Contains(out.String(), "revoke") {
		t.Error("帮助文本缺少子命令说明")
	}
	code := RunCLI([]string{"nope"}, &out, &errOut)
	if code != 2 {
		t.Fatalf("未知命令退出码 = %d，期望 2", code)
	}
}

func TestCLIApplyConflictExitCode(t *testing.T) {
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	code := RunCLI([]string{"apply", "-store", dir, "-key", "cli-conflict-winner", "-to", MockRecipientBob}, &out, &errOut)
	if code != 0 {
		t.Fatalf("首个 apply 应成功: code=%d err=%s", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = RunCLI([]string{"apply", "-store", dir, "-key", "cli-conflict-loser", "-to", MockRecipientCarol}, &out, &errOut)
	if code != 2 {
		t.Fatalf("冲突 apply 退出码 = %d，期望 2；out=%s err=%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "冲突拦截") {
		t.Fatalf("冲突输出应含冲突拦截: %s", out.String())
	}
}
