package groupdep

import (
	"bytes"
	"strings"
	"testing"
)

const testNow = "2026-12-08T02:20:04+08:00"

func runCLI(t *testing.T, dir string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	cli := NewCLI(&out, &errOut)
	if len(args) == 0 {
		t.Fatal("runCLI requires a command")
	}
	full := make([]string, 0, len(args)+4)
	full = append(full, args[0], "-dir", dir, "-now", testNow)
	full = append(full, args[1:]...)
	code = cli.Run(full)
	return out.String(), errOut.String(), code
}

func TestHashIDVectors(t *testing.T) {
	cases := []struct {
		got, want string
	}{
		{transferID("demo-t02-to-li"), "TR-9a4b09e3"},
		{transferID("auto:DI-N-02-OWN:m-chen"), "TR-be965fe8"},
		{notificationID(requestedNotifKey("TR-9a4b09e3", "m-li")), "NTF-fb6797c6"},
		{notificationID(requestedNotifKey("TR-be965fe8", "m-chen")), "NTF-dbef5463"},
		{notificationID(confirmedNotifKey("TR-9a4b09e3", "m-zhou")), "NTF-05c6753c"},
		{notificationID(confirmedNotifKey("TR-be965fe8", "m-zhou")), "NTF-adf32547"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("hash mismatch: got %s want %s", tc.got, tc.want)
		}
	}
	if key := autoTransferKey("DI-N-02-OWN", "m-chen"); key != "auto:DI-N-02-OWN:m-chen" {
		t.Fatalf("auto key = %q", key)
	}
}

func TestHelpAndUnknownCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	cli := NewCLI(&out, &errOut)
	if code := cli.Run(nil); code != 0 {
		t.Fatalf("no args code=%d", code)
	}
	if !strings.Contains(out.String(), "groupdep — 学生退选后的组内依赖逐项拆分工具") {
		t.Fatalf("usage header missing: %q", out.String())
	}
	out.Reset()
	if code := cli.Run([]string{"--help"}); code != 0 || !strings.Contains(out.String(), "resolve  transfer ID -to ID") {
		t.Fatalf("help code=%d out=%q", code, out.String())
	}
	var errBuf bytes.Buffer
	cli2 := NewCLI(&bytes.Buffer{}, &errBuf)
	if code := cli2.Run([]string{"frobnicate"}); code != 2 {
		t.Fatalf("unknown command code=%d want 2", code)
	}
	if !strings.Contains(errBuf.String(), "groupdep: 未知命令 frobnicate") {
		t.Fatalf("unknown command stderr=%q", errBuf.String())
	}
}

func TestSeedRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	if _, _, code := runCLI(t, dir, "seed"); code != 0 {
		t.Fatal("seed failed")
	}
	_, stderr, code := runCLI(t, dir, "seed")
	if code != 1 || !strings.Contains(stderr, "本地 mock 已存在") {
		t.Fatalf("re-seed code=%d stderr=%q", code, stderr)
	}
}

func TestConflictAndUnknownEntities(t *testing.T) {
	dir := t.TempDir()
	mustOK(t, dir, "seed")
	mustOK(t, dir, "withdraw", "-student", "m-zhao")

	_, stderr, code := runCLI(t, dir, "resolve", "keep", "DI-NOPE")
	if code != 1 || !strings.Contains(stderr, "未知依赖项 DI-NOPE") {
		t.Fatalf("unknown item: code=%d stderr=%q", code, stderr)
	}
	mustOK(t, dir, "resolve", "keep", "DI-N-01-OWN")
	_, stderr, code = runCLI(t, dir, "resolve", "archive", "DI-N-01-OWN")
	if code != 1 || !strings.Contains(stderr, "已按 keep 处置，不能改为 archive") {
		t.Fatalf("conflict archive: code=%d stderr=%q", code, stderr)
	}
	_, stderr, code = runCLI(t, dir, "resolve", "transfer", "DI-N-01-OWN", "-to", "m-li", "-key", "k1")
	if code != 1 || !strings.Contains(stderr, "已按 keep 处置，不能改为移交") {
		t.Fatalf("conflict transfer: code=%d stderr=%q", code, stderr)
	}
	_, stderr, code = runCLI(t, dir, "confirm", "-transfer", "TR-deadbeef", "-as", "m-li")
	if code != 1 || !strings.Contains(stderr, "未知移交请求 TR-deadbeef") {
		t.Fatalf("unknown transfer: code=%d stderr=%q", code, stderr)
	}
	_, stderr, code = runCLI(t, dir, "check", "view", "bogus:X", "-as", "m-li")
	if code != 1 || !strings.Contains(stderr, "未知资源类型 bogus") {
		t.Fatalf("bad resource type: code=%d stderr=%q", code, stderr)
	}
	_, stderr, code = runCLI(t, dir, "check", "view", "note:N-01", "-as", "nobody")
	if code != 1 || !strings.Contains(stderr, "未知成员 nobody") {
		t.Fatalf("unknown member: code=%d stderr=%q", code, stderr)
	}
	_, stderr, code = runCLI(t, dir, "check", "frob")
	if code != 1 || !strings.Contains(stderr, "用法: check <动作>") {
		t.Fatalf("check usage: code=%d stderr=%q", code, stderr)
	}
}

func mustOK(t *testing.T, dir string, args ...string) {
	t.Helper()
	stdout, stderr, code := runCLI(t, dir, args...)
	if code != 0 {
		t.Fatalf("command %v failed code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
	}
}
