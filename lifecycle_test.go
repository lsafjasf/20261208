package groupdep

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCanonicalLifecycle 以与 artifacts/ 转录相同的 23 步剧情驱动 CLI，
// 断言幂等、只读窗口、归档冻结、权限移动与 JSON 阻塞/解除阻塞等不变量。
func TestCanonicalLifecycle(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)

	if out, _, code := runCLI(t, dir, "seed"); code != 0 || !strings.Contains(out, "已写入本地 mock：") {
		t.Fatalf("seed code=%d out=%q", code, out)
	}
	if _, _, code := runCLI(t, dir, "withdraw", "-student", "m-zhao"); code != 0 {
		t.Fatal("withdraw failed")
	}
	checklist, err := st.LoadChecklist()
	if err != nil {
		t.Fatal(err)
	}
	if len(checklist.Items) != 9 {
		t.Fatalf("items=%d want 9", len(checklist.Items))
	}
	wantOrder := []string{
		"DI-N-01-OWN", "DI-N-02-OWN", "DI-N-03-ACL", "DI-N-03-REF-N-02", "DI-N-03-REF-T-02",
		"DI-T-01-OWN", "DI-T-02-DEP-T-01", "DI-T-02-OWN", "DI-T-03-DEP-T-02",
	}
	for i, want := range wantOrder {
		if checklist.Items[i].ID != want {
			t.Fatalf("item order[%d]=%s want %s", i, checklist.Items[i].ID, want)
		}
	}
	dests, err := st.LoadDestinations()
	if err != nil {
		t.Fatal(err)
	}
	if len(dests.Destinations) != 5 {
		t.Fatalf("destinations=%d want 5", len(dests.Destinations))
	}
	for _, pd := range dests.Destinations {
		if !pd.Blocking || pd.State != "pending" {
			t.Fatalf("initial PD %s not blocking/pending: %+v", pd.ID, pd)
		}
	}

	// 处置前门禁必须 BLOCKED（退出码 1）。
	out, stderr, code := runCLI(t, dir, "verify")
	if code != 1 || !strings.Contains(out, "VERIFY_RESULT=BLOCKED") {
		t.Fatalf("seed verify code=%d out=%q err=%q", code, out, stderr)
	}
	if !strings.Contains(out, "阻塞的原权限去向 5") || !strings.Contains(out, "已处置 0（保留 0 / 归档 0 / 移交 0）") {
		t.Fatalf("seed verify counts wrong:\n%s", out)
	}

	// 六项保留（含已完成 T-01 与依赖边/引用边/只读 ACL）。
	out, _, code = runCLI(t, dir, "resolve", "keep",
		"DI-T-01-OWN", "DI-T-02-DEP-T-01", "DI-T-03-DEP-T-02",
		"DI-N-03-REF-N-02", "DI-N-03-REF-T-02", "DI-N-03-ACL")
	if code != 0 || strings.Count(out, "KEEP  ") != 6 {
		t.Fatalf("keep code=%d out=%q", code, out)
	}

	// 归档 N-01：ACL 快照写入，写冻结。
	out, _, code = runCLI(t, dir, "resolve", "archive", "DI-N-01-OWN")
	if code != 0 || !strings.Contains(out, "ARCHIVE DI-N-01-OWN") || !strings.Contains(out, "写操作冻结") {
		t.Fatalf("archive code=%d out=%q", code, out)
	}

	// 移交 T-02 → m-li（显式幂等键），重复提交只返回既有单。
	out, _, code = runCLI(t, dir, "resolve", "transfer", "DI-T-02-OWN", "-to", "m-li", "-key", "demo-t02-to-li")
	if code != 0 || !strings.Contains(out, "TRANSFER DI-T-02-OWN") || !strings.Contains(out, "TR-9a4b09e3") {
		t.Fatalf("transfer t02 code=%d out=%q", code, out)
	}
	out, _, code = runCLI(t, dir, "resolve", "transfer", "DI-T-02-OWN", "-to", "m-li", "-key", "demo-t02-to-li")
	if code != 0 || !strings.HasPrefix(out, "DUPLICATE 同一移交请求 TR-9a4b09e3（键 demo-t02-to-li）") {
		t.Fatalf("dup transfer code=%d out=%q", code, out)
	}

	// 确认前接收人只读：view 放行，代办被拒且消息精确。
	if out, _, code = runCLI(t, dir, "check", "view", "task:T-02", "-as", "m-li"); code != 0 || out != "ALLOW view task:T-02 as m-li\n" {
		t.Fatalf("li view pre-confirm code=%d out=%q", code, out)
	}
	_, stderr, code = runCLI(t, dir, "check", "complete", "task:T-02", "-as", "m-li")
	if code != 1 || stderr != "groupdep: 移交尚未确认：接收人在确认前只能查看，不能代办（移交 TR-9a4b09e3：原关系方 m-zhao → 接收人 m-li，确认前接收人仅有查看权）\n" {
		t.Fatalf("li complete pre-confirm code=%d stderr=%q", code, stderr)
	}
	// 原关系方在确认前仍可代办（权限尚未移动）。
	if out, _, code = runCLI(t, dir, "check", "complete", "task:T-02", "-as", "m-zhao"); code != 0 || !strings.Contains(out, "ALLOW") {
		t.Fatalf("zhao complete pre-confirm code=%d out=%q", code, out)
	}

	// 移交 N-02 → m-chen（自动幂等键）。
	out, _, code = runCLI(t, dir, "resolve", "transfer", "DI-N-02-OWN", "-to", "m-chen")
	if code != 0 || !strings.Contains(out, "TR-be965fe8") {
		t.Fatalf("transfer n02 code=%d out=%q", code, out)
	}
	if out, _, code = runCLI(t, dir, "check", "view", "note:N-02", "-as", "m-chen"); code != 0 || out != "ALLOW view note:N-02 as m-chen\n" {
		t.Fatalf("chen view pre-confirm code=%d out=%q", code, out)
	}
	_, stderr, code = runCLI(t, dir, "check", "edit", "note:N-02", "-as", "m-chen")
	if code != 1 || !strings.Contains(stderr, "移交 TR-be965fe8") {
		t.Fatalf("chen edit pre-confirm code=%d stderr=%q", code, stderr)
	}

	// 待确认门禁仍 BLOCKED，JSON 报告含 4 个阻塞项。
	pendingJSON := filepath.Join(dir, "verify-pending.json")
	if _, _, code = runCLI(t, dir, "verify", "-out", pendingJSON); code != 1 {
		t.Fatal("pending verify should exit 1")
	}
	var pending VerifyReport
	readJSON(t, pendingJSON, &pending)
	if pending.Result != "BLOCKED" || pending.ResolvedItems != 9 || pending.KeepCount != 6 ||
		pending.ArchiveCount != 1 || pending.TransferCount != 2 || pending.PendingTransfers != 2 ||
		pending.ConfirmedTransfers != 0 || pending.BlockingDestinations != 2 ||
		pending.CompletedPreserved != 1 || pending.NotificationCount != 2 || len(pending.Blockers) != 4 {
		t.Fatalf("pending report unexpected: %+v", pending)
	}
	if pending.Blockers[0].Code != "transfer-pending" || pending.Blockers[1].Code != "transfer-pending" ||
		pending.Blockers[2].Code != "permission-destination-blocking" || pending.Blockers[3].Code != "permission-destination-blocking" {
		t.Fatalf("blocker order wrong: %+v", pending.Blockers)
	}

	// 非接收人确认被拒。
	_, stderr, code = runCLI(t, dir, "confirm", "-transfer", "TR-9a4b09e3", "-as", "m-chen")
	if code != 1 || stderr != "groupdep: 只有移交接收人本人可以确认该移交: 请求接收人是 m-li\n" {
		t.Fatalf("wrong receiver code=%d stderr=%q", code, stderr)
	}

	// 接收人确认；重复确认幂等。
	out, _, code = runCLI(t, dir, "confirm", "-transfer", "TR-be965fe8", "-as", "m-chen")
	if code != 0 || out != "CONFIRMED TR-be965fe8：m-chen 已确认接收 note N-02；原权限已幂等移动，去向记录解除阻塞。\n" {
		t.Fatalf("confirm n02 code=%d out=%q", code, out)
	}
	out, _, code = runCLI(t, dir, "confirm", "-transfer", "TR-9a4b09e3", "-as", "m-li")
	if code != 0 || !strings.Contains(out, "CONFIRMED TR-9a4b09e3：m-li 已确认接收 task T-02") {
		t.Fatalf("confirm t02 code=%d out=%q", code, out)
	}
	out, _, code = runCLI(t, dir, "confirm", "-transfer", "TR-9a4b09e3", "-as", "m-li")
	if code != 0 || !strings.Contains(out, "此前已确认：重复确认幂等返回") {
		t.Fatalf("dup confirm code=%d out=%q", code, out)
	}
	// 再次重复提交同一移交请求：计数增加但不新增通知/单据。
	if _, _, code = runCLI(t, dir, "resolve", "transfer", "DI-T-02-OWN", "-to", "m-li", "-key", "demo-t02-to-li"); code != 0 {
		t.Fatal("second duplicate transfer failed")
	}

	// 最终门禁 PASS，blockers 为空数组（不是 null）。
	finalJSON := filepath.Join(dir, "verify-final.json")
	out, _, code = runCLI(t, dir, "verify", "-out", finalJSON)
	if code != 0 || !strings.Contains(out, "VERIFY_RESULT=PASS") {
		t.Fatalf("final verify code=%d out=%q", code, out)
	}
	finalBytes, _ := os.ReadFile(finalJSON)
	if !strings.Contains(string(finalBytes), `"blockers": []`) {
		t.Fatalf("final blockers should be []: %s", finalBytes)
	}
	var final VerifyReport
	readJSON(t, finalJSON, &final)
	if final.Result != "PASS" || final.PendingTransfers != 0 || final.ConfirmedTransfers != 2 ||
		final.BlockingDestinations != 0 || final.NotificationCount != 4 || len(final.Blockers) != 0 {
		t.Fatalf("final report unexpected: %+v", final)
	}

	// 确认后的权限移动与归档冻结矩阵。
	checkAllow(t, dir, "complete", "task:T-02", "m-li")
	checkDeny(t, dir, "complete", "task:T-02", "m-zhao", "无权 complete task:T-02 as m-zhao")
	checkAllow(t, dir, "assign", "task:T-02", "m-li")
	checkDeny(t, dir, "complete", "task:T-01", "m-li", "无权 complete task:T-01 as m-li")
	checkDeny(t, dir, "view", "task:T-02", "m-wang", "无权 view task:T-02 as m-wang")
	checkAllow(t, dir, "edit", "note:N-02", "m-chen")
	checkAllow(t, dir, "comment", "note:N-02", "m-chen")
	checkDeny(t, dir, "edit", "note:N-02", "m-zhao", "无权 edit note:N-02 as m-zhao")
	checkAllow(t, dir, "view", "note:N-02", "m-wang")
	checkAllow(t, dir, "edit", "note:N-02", "m-li")
	checkDeny(t, dir, "edit", "note:N-01", "m-zhou", "材料已归档，写操作冻结（note N-01）")
	checkDeny(t, dir, "comment", "note:N-01", "m-chen", "材料已归档，写操作冻结（note N-01）")
	checkAllow(t, dir, "view", "note:N-01", "m-chen")
	checkAllow(t, dir, "view", "note:N-01", "m-li")
	checkDeny(t, dir, "edit", "note:N-03", "m-zhao", "无权 edit note:N-03 as m-zhao")
	checkDeny(t, dir, "comment", "note:N-03", "m-li", "无权 comment note:N-03 as m-li")
	checkAllow(t, dir, "comment", "note:N-03", "m-wang")
	checkAllow(t, dir, "complete", "task:T-03", "m-wang")
	checkAllow(t, dir, "complete", "task:T-04", "m-chen")
	checkDeny(t, dir, "comment", "task:T-02", "m-li", "未知操作 comment（支持 view/edit/comment/complete/assign）")
	checkDeny(t, dir, "assign", "note:N-02", "m-chen", "未知操作 assign（支持 view/edit/comment/complete/assign）")

	// 台账终态不变量。
	transfers, err := st.LoadTransfers()
	if err != nil {
		t.Fatal(err)
	}
	if len(transfers.Transfers) != 2 {
		t.Fatalf("transfers=%d want 2", len(transfers.Transfers))
	}
	byID := map[string]Transfer{}
	for _, tr := range transfers.Transfers {
		byID[tr.ID] = tr
	}
	t02 := byID["TR-9a4b09e3"]
	if t02.Status != "confirmed" || t02.DuplicateSubmissions != 2 || !t02.Applied {
		t.Fatalf("t02 transfer state wrong: %+v", t02)
	}
	if got := strings.Join(t02.NotificationIDs, ","); got != "NTF-fb6797c6,NTF-05c6753c" {
		t.Fatalf("t02 notifications=%s", got)
	}
	n02 := byID["TR-be965fe8"]
	if n02.IdempotencyKey != "auto:DI-N-02-OWN:m-chen" || n02.DuplicateSubmissions != 0 {
		t.Fatalf("n02 transfer wrong: %+v", n02)
	}
	if got := strings.Join(n02.NotificationIDs, ","); got != "NTF-dbef5463,NTF-adf32547" {
		t.Fatalf("n02 notifications=%s", got)
	}
	notifs, err := st.LoadNotifications()
	if err != nil {
		t.Fatal(err)
	}
	if len(notifs.Notifications) != 4 {
		t.Fatalf("notifications=%d want 4（重复提交不得重复通知）", len(notifs.Notifications))
	}
	keys := map[string]bool{}
	for _, n := range notifs.Notifications {
		if keys[n.Key] {
			t.Fatalf("duplicate notification key %s", n.Key)
		}
		keys[n.Key] = true
	}
	dests, err = st.LoadDestinations()
	if err != nil {
		t.Fatal(err)
	}
	for _, pd := range dests.Destinations {
		if pd.Blocking {
			t.Fatalf("PD %s still blocking", pd.ID)
		}
	}
	var archived *PermissionDestination
	for i := range dests.Destinations {
		if dests.Destinations[i].ID == "PD-DI-N-01-OWN" {
			archived = &dests.Destinations[i]
		}
	}
	if archived == nil || archived.Kind != "archived" || len(archived.ACLSnapshot) != 5 {
		t.Fatalf("archive PD snapshot wrong: %+v", archived)
	}
}

func checkAllow(t *testing.T, dir, action, ref, actor string) {
	t.Helper()
	out, stderr, code := runCLI(t, dir, "check", action, ref, "-as", actor)
	if code != 0 {
		t.Fatalf("ALLOW expected %s %s as %s but code=%d stderr=%q out=%q", action, ref, actor, code, stderr, out)
	}
	want := "ALLOW " + action + " " + ref + " as " + actor + "\n"
	if out != want {
		t.Fatalf("allow output=%q want %q", out, want)
	}
}

func checkDeny(t *testing.T, dir, action, ref, actor, wantMsg string) {
	t.Helper()
	_, stderr, code := runCLI(t, dir, "check", action, ref, "-as", actor)
	if code != 1 {
		t.Fatalf("DENY expected for %s %s as %s but code=0", action, ref, actor)
	}
	want := "groupdep: " + wantMsg + "\n"
	if stderr != want {
		t.Fatalf("deny stderr=%q want %q", stderr, want)
	}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatal(err)
	}
}
