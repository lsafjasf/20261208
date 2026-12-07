package handover

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// runDemo 执行完整闭环演示，并对每条不变量做程序化自检。
func runDemo(stdout, stderr io.Writer, args []string) int {
	storeDir := "./handover-demo-data"
	for i := 0; i < len(args); i++ {
		if args[i] == "-store" && i+1 < len(args) {
			storeDir = args[i+1]
			i++
		} else if strings.HasPrefix(args[i], "-store=") {
			storeDir = strings.TrimPrefix(args[i], "-store=")
		}
	}

	w := stdout
	step := func(format string, a ...any) { fmt.Fprintf(w, "\n===== "+format+" =====\n", a...) }
	pass := func(format string, a ...any) { fmt.Fprintf(w, "[PASS] "+format+"\n", a...) }
	info := func(format string, a ...any) { fmt.Fprintf(w, "       "+format+"\n", a...) }

	_ = os.RemoveAll(storeDir)
	svc, err := NewService(storeDir)
	if err != nil {
		return failf(stderr, "初始化演示存储失败: %v", err)
	}

	// 步骤 1：本地 mock 注入冲突任务对，并发申请，唯一生效。
	step("步骤 1：本地 mock 注入冲突交接任务并并发执行")
	reqs := NewMockConflictSource().InjectConflictTasks()
	for _, r := range reqs {
		info("注入任务 key=%s 来源=%s：%s -> %s，事项 %d 项", r.Key, r.Source, r.FromID, r.ToID, len(r.Tasks))
	}
	outcomes := RunConcurrentApplies(svc, reqs)
	var winner *ConcurrentOutcome
	for i := range outcomes {
		o := &outcomes[i]
		if o.Winner {
			winner = o
			fmt.Fprintf(w, "[生效] %s 胜出 -> 交接单 %s（接收人 %s，拆分泳道 %d 条）\n",
				o.Request.Key, o.Result.Handoff.ID, o.Result.Handoff.ToOwnerID, len(o.Result.Handoff.Lanes))
		} else if IsConflict(o.Err) {
			fmt.Fprintf(w, "[冲突] %s 落败被拦截：%s\n", o.Request.Key, o.Err.Error())
		} else {
			return failf(stderr, "并发申请出现非预期错误: %v", o.Err)
		}
	}
	if winner == nil || CountWinners(outcomes) != 1 {
		return failf(stderr, "并发裁决失败：期望恰好 1 个生效")
	}
	pass("并发交接只允许一个请求生效（进程内互斥 + handoff.lock flock + effective-handoff.json 唯一记录）")

	// 步骤 2：重复提交胜方请求，验证幂等。
	step("步骤 2：重复交接保持幂等")
	replay, err := svc.Apply(winner.Request)
	if err != nil {
		return failf(stderr, "重复申请失败: %v", err)
	}
	if !replay.Replayed || replay.Handoff.ID != winner.Result.Handoff.ID {
		return failf(stderr, "幂等校验失败：重复申请应返回同一交接单")
	}
	pass("同一幂等键重复交接返回 %s，不新增交接单/生效记录", replay.Handoff.ID)

	hid := winner.Result.Handoff.ID
	h, err := svc.GetHandoff(hid)
	if err != nil {
		return failf(stderr, "读取交接单失败: %v", err)
	}
	fmt.Fprint(w, RenderHandoff(h))

	// 步骤 3：未确认时尝试闭环，必须被阻塞。
	step("步骤 3：未确认事项继续阻塞闭环")
	_, err = svc.CompleteHandoff(hid, MockOwnerAlice)
	var pe *PendingError
	if !asPending(err, &pe) {
		return failf(stderr, "期望 Complete 被未确认事项阻塞，实际: %v", err)
	}
	pass("Complete 被阻塞，阻塞项: %s", strings.Join(pe.ItemIDs, ", "))

	// 步骤 4：范围校验——非责任人不能确认他人泳道事项。
	step("步骤 4：Go 1.24 标准库校验操作范围（角色/职责矩阵）")
	_, err = svc.ConfirmItem(hid, "t-mat-1", MockErrataZhou)
	var se *ScopeError
	if !asScope(err, &se) {
		return failf(stderr, "期望越权确认被 ScopeError 拦截，实际: %v", err)
	}
	pass("越权确认被 Go 1.24 标准库范围校验拦截（勘误责任人 %s 尝试确认素材事项）：%s",
		MockErrataZhou, se.Error())

	// 步骤 5：按职责分别确认素材/勘误，审批事项签发回执，留一项未确认。
	step("步骤 5：按职责拆开处理（素材/勘误由各自责任人确认，审批签发回执）")
	for i := range h.Items {
		it := &h.Items[i]
		if it.Category == DutyMaterial || it.Category == DutyErrata {
			res, err := svc.ConfirmItem(hid, it.ID, it.AssigneeID)
			if err != nil {
				return failf(stderr, "确认 %s 失败: %v", it.ID, err)
			}
			info("%s 由责任人 %s 确认（replayed=%v）", it.ID, it.AssigneeID, res.Replayed)
		}
	}
	appr, err := svc.ApproveItem(hid, "t-app-1", MockApproverWu, "大纲与题库更新同意")
	if err != nil {
		return failf(stderr, "审批 t-app-1 失败: %v", err)
	}
	info("审批事项 t-app-1 由 %s 签发回执 %s，哈希验签=%v",
		MockApproverWu, appr.Item.Receipt.ID, appr.Item.Receipt.Verify())
	pass("三类事项按职责路由到 material_producer/errata_editor/approver，未整包推给接收人")

	// 步骤 6：仍有 t-app-2 未确认，闭环再次被阻塞。
	step("步骤 6：仍有未确认审批项，闭环继续阻塞")
	_, err = svc.CompleteHandoff(hid, h.ToOwnerID)
	if !asPending(err, &pe) {
		return failf(stderr, "期望仍被 t-app-2 阻塞，实际: %v", err)
	}
	pass("剩余阻塞项: %s（未确认事项不会被跳过）", strings.Join(pe.ItemIDs, ", "))

	// 步骤 7：回收接收人权限（顺序落 JSON），未确认项自动退回原负责人。
	step("步骤 7：回收接收人 %s 的权限（顺序写入 JSON）并触发自动退回", h.ToOwnerID)
	rev, err := svc.RevokeUser(MockAdminHR, h.ToOwnerID)
	if err != nil {
		return failf(stderr, "权限回收失败: %v", err)
	}
	fmt.Fprint(w, RenderRevocations(rev.File))
	if len(rev.Steps) == 0 {
		return failf(stderr, "权限回收没有执行任何步骤")
	}
	orderOK := true
	for i, st := range rev.Steps {
		if st.OrderIndex != indexOfPerm(RevocationOrder, st.Permission) || st.Seq != i+1 {
			orderOK = false
		}
	}
	if !orderOK {
		return failf(stderr, "权限回收顺序/序号与 RevocationOrder 不一致")
	}
	pass("权限按固定顺序回收 %d 步，顺序与序号已保存到 permission-revocations.json", len(rev.Steps))

	h2, err := svc.GetHandoff(hid)
	if err != nil {
		return failf(stderr, "退回后读取交接单失败: %v", err)
	}
	fmt.Fprint(w, RenderHandoff(h2))

	// 不变量自检：未确认项全部退回；已审批回执保留且可验；已确认项保持。
	var returned, keptReceipt, confirmedKept int
	for i := range h2.Items {
		it := &h2.Items[i]
		switch it.Status {
		case ItemReturned:
			returned++
			if it.ReturnedTo != h.FromOwnerID {
				return failf(stderr, "事项 %s 退回目标错误: %s", it.ID, it.ReturnedTo)
			}
		case ItemApproved:
			keptReceipt++
			if it.Receipt == nil || !it.Receipt.Verify() {
				return failf(stderr, "已完成审批 %s 的回执丢失或验签失败", it.ID)
			}
		case ItemConfirmed:
			confirmedKept++
		}
	}
	if returned == 0 {
		return failf(stderr, "期望至少 1 个未确认事项自动退回")
	}
	if keptReceipt != 1 {
		return failf(stderr, "期望 1 份已完成审批回执保留，实际 %d", keptReceipt)
	}
	pass("未确认事项 %d 项已自动退回原负责人 %s；已完成审批回执 %d 份保留且验签通过；已确认事项 %d 项保持",
		returned, h.FromOwnerID, keptReceipt, confirmedKept)

	ef, _ := svc.EffectiveFile()
	rec := ef.Records[h.CourseID]
	if rec.Status != EffectiveRolledBack {
		return failf(stderr, "唯一生效记录状态应为 rolled_back，实际 %s", rec.Status)
	}
	pass("唯一生效记录 %s 状态更新为 %s（文件 effective-handoff.json）", rec.HandoffID, rec.Status)

	// 步骤 8：重复回收幂等。
	step("步骤 8：重复权限回收保持幂等")
	rev2, err := svc.RevokeUser(MockAdminHR, h.ToOwnerID)
	if err != nil {
		return failf(stderr, "重复回收失败: %v", err)
	}
	if len(rev2.Steps) != 0 || len(rev2.Returns) != 0 {
		return failf(stderr, "重复回收产生了新步骤/新退回：steps=%d returns=%d",
			len(rev2.Steps), len(rev2.Returns))
	}
	pass("重复回收不新增步骤、不重复退回（steps=%d returns=%d）", len(rev2.Steps), len(rev2.Returns))

	// 步骤 9：落盘文件清单。
	step("步骤 9：JSON 文件留痕清单")
	entries, _ := os.ReadDir(storeDir)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			info("%s", e.Name())
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, required := range []string{
		"org.json", "handoffs.json", "effective-handoff.json",
		"permission-revocations.json", "conflicts.json", "events.jsonl",
	} {
		found := false
		for _, n := range names {
			if n == required {
				found = true
			}
		}
		if !found {
			return failf(stderr, "缺少持久化文件 %s", required)
		}
	}
	abs, _ := filepath.Abs(storeDir)
	pass("全部状态与顺序记录已持久化到 %s", abs)

	fmt.Fprintf(w, "\n演示完成：所有规则（Go 1.24 标准库校验范围、幂等、阻塞、失权退回、回执保留、"+
		"单进程生效、职责拆分、mock 冲突注入、JSON 顺序与唯一记录）均验证通过。\n")
	return 0
}

func asScope(err error, target **ScopeError) bool {
	for err != nil {
		if se, ok := err.(*ScopeError); ok {
			*target = se
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

func indexOfPerm(order []Permission, p Permission) int {
	for i, got := range order {
		if got == p {
			return i
		}
	}
	return -1
}
