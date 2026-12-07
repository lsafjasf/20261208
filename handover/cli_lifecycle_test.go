package handover

import (
	"bytes"
	"strings"
	"testing"
)

// TestCLIFullLifecycle 通过命令行子命令驱动完整流程，验证退出码与中文输出。
func TestCLIFullLifecycle(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := RunCLI(args, &out, &errOut)
		return code, out.String(), errOut.String()
	}

	code, out, errOut := run("init", "-store", dir)
	if code != 0 || !strings.Contains(out, "已初始化存储") {
		t.Fatalf("init 失败 code=%d err=%s out=%s", code, errOut, out)
	}

	code, out, errOut = run("apply", "-store", dir, "-key", "cli-life-1")
	if code != 0 {
		t.Fatalf("apply 失败 code=%d err=%s", code, errOut)
	}
	hid := extractHandoffID(t, out)

	// 重复 apply 同键 -> 幂等提示。
	code, out, _ = run("apply", "-store", dir, "-key", "cli-life-1")
	if code != 0 || !strings.Contains(out, "幂等命中") {
		t.Fatalf("重复 apply 应幂等: code=%d out=%s", code, out)
	}

	// 未确认 -> complete 退出码 3（阻塞）。
	code, out, _ = run("complete", "-store", dir, "-handoff", hid, "-by", MockOwnerAlice)
	if code != 3 || !strings.Contains(out, "交接被阻塞") {
		t.Fatalf("未确认 complete 应退出 3: code=%d out=%s", code, out)
	}

	// 越权 confirm -> 退出 1 且错误含范围校验。
	code, _, errOut = run("confirm", "-store", dir, "-handoff", hid, "-item", "t-mat-1", "-by", MockErrataZhou)
	if code != 1 || !strings.Contains(errOut, "操作超出允许范围") {
		t.Fatalf("越权 confirm 应失败: code=%d err=%s", code, errOut)
	}

	// 按职责确认/审批。
	for _, c := range []struct{ item, by string }{
		{"t-mat-1", MockProducerLin}, {"t-mat-2", MockProducerLin},
		{"t-err-1", MockErrataZhou}, {"t-err-2", MockErrataZhou},
	} {
		code, out, errOut = run("confirm", "-store", dir, "-handoff", hid, "-item", c.item, "-by", c.by)
		if code != 0 || !strings.Contains(out, "已确认事项") {
			t.Fatalf("confirm %s 失败 code=%d err=%s out=%s", c.item, code, errOut, out)
		}
	}
	for _, item := range []string{"t-app-1", "t-app-2"} {
		code, out, errOut = run("approve", "-store", dir, "-handoff", hid, "-item", item, "-by", MockApproverWu)
		if code != 0 || !strings.Contains(out, "审批通过，回执") || !strings.Contains(out, "验签 true") {
			t.Fatalf("approve %s 失败 code=%d err=%s out=%s", item, code, errOut, out)
		}
	}

	code, out, errOut = run("complete", "-store", dir, "-handoff", hid, "-by", MockRecipientBob)
	if code != 0 || !strings.Contains(out, "交接闭环完成") {
		t.Fatalf("全部处理后 complete 应成功: code=%d err=%s out=%s", code, errOut, out)
	}

	// effective / revocations / conflicts 查询命令均可运行。
	if code, out, _ := run("effective", "-store", dir); code != 0 || !strings.Contains(out, "cli-life-1") {
		t.Fatalf("effective 异常 code=%d out=%s", code, out)
	}
	if code, out, _ := run("revocations", "-store", dir); code != 0 || !strings.Contains(out, "权限回收顺序") {
		t.Fatalf("revocations 异常 code=%d out=%s", code, out)
	}
	if code, out, _ := run("conflicts", "-store", dir); code != 0 || !strings.Contains(out, "暂无冲突") {
		t.Fatalf("conflicts 异常 code=%d out=%s", code, out)
	}
	if code, out, _ := run("status", "-store", dir, "-handoff", hid); code != 0 || !strings.Contains(out, "已完成交接") {
		t.Fatalf("status 异常 code=%d out=%s", code, out)
	}
}

// TestCLIRevokeCommand 验证 revoke 命令驱动自动退回与 JSON 渲染。
func TestCLIRevokeCommand(t *testing.T) {
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	code := RunCLI([]string{"apply", "-store", dir, "-key", "cli-revoke-1"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("apply: %s", errOut.String())
	}
	hid := extractHandoffID(t, out.String())

	out.Reset()
	errOut.Reset()
	code = RunCLI([]string{"revoke", "-store", dir, "-user", MockRecipientBob, "-actor", MockAdminHR}, &out, &errOut)
	if code != 0 {
		t.Fatalf("revoke 失败 code=%d err=%s", code, errOut.String())
	}
	text := out.String()
	for _, want := range []string{
		"权限回收顺序", "approval.approve", "course.owner",
		"失权自动退回", "t-mat-2", "t-err-2", "t-app-2",
		"退回原负责人 u-alice", "回收步骤 5 条",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("revoke 输出缺少 %q\n%s", want, text)
		}
	}

	out.Reset()
	code = RunCLI([]string{"status", "-store", dir, "-handoff", hid}, &out, &errOut)
	if code != 0 || !strings.Contains(out.String(), "失权退回") {
		t.Fatalf("退回后 status 异常 code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
}

func extractHandoffID(t *testing.T, applyOutput string) string {
	t.Helper()
	for _, line := range strings.Split(applyOutput, "\n") {
		if strings.Contains(line, "交接已生效：") {
			id := strings.TrimSpace(strings.TrimPrefix(line, "交接已生效："))
			if id == "" {
				t.Fatalf("无法从输出解析交接单 ID: %q", line)
			}
			return id
		}
	}
	t.Fatalf("apply 输出中未找到交接单 ID:\n%s", applyOutput)
	return ""
}
