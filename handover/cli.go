package handover

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
)

// RunCLI 是命令行入口，返回进程退出码。
func RunCLI(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stdout)
		return 0
	}
	cmd := args[0]
	rest := args[1:]
	switch cmd {
	case "demo":
		return runDemo(stdout, stderr, rest)
	case "init":
		return cmdInit(stdout, stderr, rest)
	case "apply":
		return cmdApply(stdout, stderr, rest)
	case "list":
		return cmdList(stdout, stderr, rest)
	case "status":
		return cmdStatus(stdout, stderr, rest)
	case "confirm":
		return cmdConfirm(stdout, stderr, rest)
	case "approve":
		return cmdApprove(stdout, stderr, rest)
	case "complete":
		return cmdComplete(stdout, stderr, rest)
	case "revoke":
		return cmdRevoke(stdout, stderr, rest)
	case "effective":
		return cmdEffective(stdout, stderr, rest)
	case "revocations":
		return cmdRevocations(stdout, stderr, rest)
	case "conflicts":
		return cmdConflicts(stdout, stderr, rest)
	case "conflict":
		return cmdConflict(stdout, stderr, rest)
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "未知子命令: %s\n\n", cmd)
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `handover — 课程负责人交接（Go 1.24 纯标准库）

用法: handover <子命令> [参数]

  demo          端到端演示：mock 冲突并发 -> 幂等 -> 职责拆分 -> 阻塞 ->
                确认/审批回执 -> 失权自动退回 -> JSON 留痕
  init          用本地 mock 组织名册初始化存储目录
  apply         发起交接（默认注入 mock 三类事项；-tasks 指定 JSON 文件）
  list          列出交接单
  status        查看交接单详情（-handoff ID）
  confirm       责任人确认素材/勘误事项（-handoff -item -by）
  approve       审批人签发审批回执（-handoff -item -by [-comment]）
  complete      闭环交接（存在未确认事项时被阻塞）
  revoke        按固定顺序回收用户权限并自动退回未确认交接项（-user -actor）
  effective     查看唯一生效记录（[-course ID]）
  revocations   查看权限回收顺序与记录
  conflicts     查看冲突交接记录
  conflict      从本地 mock 注入冲突任务对并并发裁决

全局参数:
  -store DIR    存储目录（默认 ./handover-data）
`)
}

type commonFlags struct {
	store string
	fs    *flag.FlagSet
}

func newCommonFlags(name string, args []string) (*commonFlags, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	cf := &commonFlags{fs: fs}
	fs.StringVar(&cf.store, "store", "./handover-data", "JSON 存储目录")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	return cf, nil
}

func failf(stderr io.Writer, format string, args ...any) int {
	fmt.Fprintf(stderr, "错误: "+format+"\n", args...)
	return 1
}

func cmdInit(stdout, stderr io.Writer, args []string) int {
	cf, err := newCommonFlags("init", args)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	svc, err := NewService(cf.store)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	org, _ := svc.Org()
	fmt.Fprintf(stdout, "已初始化存储 %s：课程 %d 门，用户 %d 个（org.json）\n",
		cf.store, len(org.Courses), len(org.Users))
	return 0
}

func cmdApply(stdout, stderr io.Writer, args []string) int {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	store := fs.String("store", "./handover-data", "存储目录")
	course := fs.String("course", MockCourseID, "课程 ID")
	from := fs.String("from", MockOwnerAlice, "原负责人 ID")
	to := fs.String("to", MockRecipientBob, "接收人 ID")
	key := fs.String("key", "", "幂等键（为空按内容派生）")
	tasksFile := fs.String("tasks", "", "事项 JSON 文件（[]WorkTask）；缺省用 mock 三类事项")
	if err := fs.Parse(args); err != nil {
		return failf(stderr, "%v", err)
	}
	tasks := MockSeedTasks()
	if *tasksFile != "" {
		raw, err := os.ReadFile(*tasksFile)
		if err != nil {
			return failf(stderr, "读取 tasks 文件: %v", err)
		}
		if err := json.Unmarshal(raw, &tasks); err != nil {
			return failf(stderr, "解析 tasks JSON: %v", err)
		}
	}
	svc, err := NewService(*store)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	req := HandoffRequest{Key: *key, Source: "cli", CourseID: *course, FromID: *from, ToID: *to, Tasks: tasks}
	res, err := svc.Apply(req)
	if err != nil {
		var ce *ConflictError
		if asConflict(err, &ce) {
			fmt.Fprintf(stdout, "冲突拦截：%s\n", ce.Error())
			return 2
		}
		return failf(stderr, "%v", err)
	}
	if res.Replayed {
		fmt.Fprintf(stdout, "幂等命中：重复交接返回既有单 %s（未重复生效）\n", res.Handoff.ID)
	} else {
		fmt.Fprintf(stdout, "交接已生效：%s\n", res.Handoff.ID)
	}
	fmt.Fprint(stdout, RenderHandoff(res.Handoff))
	return 0
}

func asConflict(err error, target **ConflictError) bool {
	for err != nil {
		if ce, ok := err.(*ConflictError); ok {
			*target = ce
			return true
		}
		type unwrapper interface{ Unwrap() error }
		u, ok := err.(unwrapper)
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

func cmdList(stdout, stderr io.Writer, args []string) int {
	cf, err := newCommonFlags("list", args)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	svc, err := NewService(cf.store)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	hs, err := svc.ListHandoffs()
	if err != nil {
		return failf(stderr, "%v", err)
	}
	if len(hs) == 0 {
		fmt.Fprintln(stdout, "（暂无交接单）")
		return 0
	}
	for _, h := range hs {
		fmt.Fprintf(stdout, "%s | %s | %s -> %s | items=%d pending=%d | key=%s\n",
			h.ID, HandoffStatusCN(h.Status), h.FromOwnerID, h.ToOwnerID,
			len(h.Items), len(h.PendingItems()), h.IdempotencyKey)
	}
	return 0
}

func cmdStatus(stdout, stderr io.Writer, args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	store := fs.String("store", "./handover-data", "存储目录")
	id := fs.String("handoff", "", "交接单 ID")
	if err := fs.Parse(args); err != nil || *id == "" {
		return failf(stderr, "用法: status -handoff ID [-store DIR]")
	}
	svc, err := NewService(*store)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	h, err := svc.GetHandoff(*id)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	fmt.Fprint(stdout, RenderHandoff(h))
	return 0
}

func cmdConfirm(stdout, stderr io.Writer, args []string) int {
	fs := flag.NewFlagSet("confirm", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	store := fs.String("store", "./handover-data", "存储目录")
	hid := fs.String("handoff", "", "交接单 ID")
	iid := fs.String("item", "", "事项 ID")
	by := fs.String("by", "", "确认人 ID（须为事项责任人）")
	if err := fs.Parse(args); err != nil || *hid == "" || *iid == "" || *by == "" {
		return failf(stderr, "用法: confirm -handoff ID -item ID -by USER [-store DIR]")
	}
	svc, err := NewService(*store)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	res, err := svc.ConfirmItem(*hid, *iid, *by)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	if res.Replayed {
		fmt.Fprintf(stdout, "重复确认幂等：事项 %s 已是 %s\n", res.Item.ID, StatusCN(res.Item.Status))
	} else {
		fmt.Fprintf(stdout, "已确认事项 %s（%s）by %s\n", res.Item.ID, res.Item.LaneName, *by)
	}
	return 0
}

func cmdApprove(stdout, stderr io.Writer, args []string) int {
	fs := flag.NewFlagSet("approve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	store := fs.String("store", "./handover-data", "存储目录")
	hid := fs.String("handoff", "", "交接单 ID")
	iid := fs.String("item", "", "审批事项 ID")
	by := fs.String("by", MockApproverWu, "审批人 ID")
	comment := fs.String("comment", "同意上线", "审批意见")
	if err := fs.Parse(args); err != nil || *hid == "" || *iid == "" {
		return failf(stderr, "用法: approve -handoff ID -item ID [-by USER] [-comment TEXT]")
	}
	svc, err := NewService(*store)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	res, err := svc.ApproveItem(*hid, *iid, *by, *comment)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	if res.Replayed {
		fmt.Fprintf(stdout, "重复审批幂等：回执 %s 仍有效（验签 %v）\n",
			res.Item.Receipt.ID, res.Item.Receipt.Verify())
	} else {
		fmt.Fprintf(stdout, "审批通过，回执 %s（哈希 %s，验签 %v）\n",
			res.Item.Receipt.ID, res.Item.Receipt.Hash[:16], res.Item.Receipt.Verify())
	}
	return 0
}

func cmdComplete(stdout, stderr io.Writer, args []string) int {
	fs := flag.NewFlagSet("complete", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	store := fs.String("store", "./handover-data", "存储目录")
	hid := fs.String("handoff", "", "交接单 ID")
	by := fs.String("by", MockOwnerAlice, "操作人 ID")
	if err := fs.Parse(args); err != nil || *hid == "" {
		return failf(stderr, "用法: complete -handoff ID [-by USER]")
	}
	svc, err := NewService(*store)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	h, err := svc.CompleteHandoff(*hid, *by)
	if err != nil {
		var pe *PendingError
		if asPending(err, &pe) {
			fmt.Fprintf(stdout, "交接被阻塞：%s\n", pe.Error())
			return 3
		}
		return failf(stderr, "%v", err)
	}
	fmt.Fprintf(stdout, "交接闭环完成：%s，课程负责人已转移给 %s\n", h.ID, h.ToOwnerID)
	return 0
}

func asPending(err error, target **PendingError) bool {
	for err != nil {
		if pe, ok := err.(*PendingError); ok {
			*target = pe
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

func cmdRevoke(stdout, stderr io.Writer, args []string) int {
	fs := flag.NewFlagSet("revoke", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	store := fs.String("store", "./handover-data", "存储目录")
	user := fs.String("user", "", "被回收权限的接收人 ID")
	actor := fs.String("actor", MockAdminHR, "执行回收的管理员 ID")
	if err := fs.Parse(args); err != nil || *user == "" {
		return failf(stderr, "用法: revoke -user ID [-actor ADMIN] [-store DIR]")
	}
	svc, err := NewService(*store)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	res, err := svc.RevokeUser(*actor, *user)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	fmt.Fprint(stdout, RenderRevocations(res.File))
	fmt.Fprintf(stdout, "\n回收步骤 %d 条，自动退回事项 %d 项，受影响交接单 %v\n",
		len(res.Steps), len(res.Returns), res.AffectedHandoffs)
	return 0
}

func cmdEffective(stdout, stderr io.Writer, args []string) int {
	cf, err := newCommonFlags("effective", args)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	svc, err := NewService(cf.store)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	ef, err := svc.EffectiveFile()
	if err != nil {
		return failf(stderr, "%v", err)
	}
	fmt.Fprint(stdout, RenderEffective(ef))
	return 0
}

func cmdRevocations(stdout, stderr io.Writer, args []string) int {
	cf, err := newCommonFlags("revocations", args)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	svc, err := NewService(cf.store)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	rf, err := svc.RevocationFile()
	if err != nil {
		return failf(stderr, "%v", err)
	}
	fmt.Fprint(stdout, RenderRevocations(rf))
	return 0
}

func cmdConflicts(stdout, stderr io.Writer, args []string) int {
	cf, err := newCommonFlags("conflicts", args)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	svc, err := NewService(cf.store)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	cs, err := svc.Conflicts()
	if err != nil {
		return failf(stderr, "%v", err)
	}
	fmt.Fprint(stdout, RenderConflicts(cs))
	return 0
}

func cmdConflict(stdout, stderr io.Writer, args []string) int {
	cf, err := newCommonFlags("conflict", args)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	svc, err := NewService(cf.store)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	source := NewMockConflictSource()
	reqs := source.InjectConflictTasks()
	fmt.Fprintf(stdout, "[mock] 从本地 mock 注入 %d 个冲突交接任务：\n", len(reqs))
	for _, r := range reqs {
		fmt.Fprintf(stdout, "  - key=%s source=%s %s -> %s tasks=%d\n",
			r.Key, r.Source, r.FromID, r.ToID, len(r.Tasks))
	}
	outcomes := RunConcurrentApplies(svc, reqs)
	wi, li := -1, -1
	for _, o := range outcomes {
		switch {
		case o.Winner:
			wi = o.Index
			fmt.Fprintf(stdout, "[生效] %s 胜出：交接单 %s（接收人 %s，PID %d）\n",
				o.Request.Key, o.Result.Handoff.ID, o.Result.Handoff.ToOwnerID, os.Getpid())
		case IsConflict(o.Err):
			li = o.Index
			fmt.Fprintf(stdout, "[冲突] %s 被唯一记录拦截：%s\n", o.Request.Key, o.Err.Error())
		default:
			return failf(stderr, "并发申请出现非冲突错误: %v", o.Err)
		}
	}
	if CountWinners(outcomes) != 1 || li < 0 || wi < 0 {
		return failf(stderr, "并发裁决不符合“仅一个生效”：winners=%d", CountWinners(outcomes))
	}
	fmt.Fprintln(stdout)
	ef, _ := svc.EffectiveFile()
	fmt.Fprint(stdout, RenderEffective(ef))
	cs, _ := svc.Conflicts()
	fmt.Fprint(stdout, RenderConflicts(cs))
	return 0
}
