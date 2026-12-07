package handover

import (
	"fmt"
	"strings"
	"text/tabwriter"
)

// StatusCN 返回状态的中文展示。
func StatusCN(s ItemStatus) string {
	switch s {
	case ItemPending:
		return "未确认(阻塞)"
	case ItemConfirmed:
		return "已确认"
	case ItemApproved:
		return "已审批+回执"
	case ItemReturned:
		return "已退回原负责人"
	default:
		return string(s)
	}
}

// HandoffStatusCN 返回交接单状态中文。
func HandoffStatusCN(s HandoffStatus) string {
	switch s {
	case HandoffActive:
		return "生效中（事项未闭环）"
	case HandoffCompleted:
		return "已完成交接"
	case HandoffReturned:
		return "失权退回"
	default:
		return string(s)
	}
}

// RenderHandoff 以纯文本表格渲染一张交接单的职责泳道与事项状态。
func RenderHandoff(h *Handoff) string {
	var b strings.Builder
	fmt.Fprintf(&b, "交接单 %s  状态：%s\n", h.ID, HandoffStatusCN(h.Status))
	fmt.Fprintf(&b, "课程：%s（%s）\n", h.CourseTitle, h.CourseID)
	fmt.Fprintf(&b, "原负责人：%s（%s） -> 接收人：%s（%s）\n",
		h.FromOwnerName, h.FromOwnerID, h.ToOwnerName, h.ToOwnerID)
	fmt.Fprintf(&b, "幂等键：%s  来源：%s  生效进程 PID：%d\n",
		h.IdempotencyKey, orDash(h.Source), h.AppliedPID)

	w := tabwriter.NewWriter(&b, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "\n[职责泳道]")
	fmt.Fprintln(w, "泳道\t职责角色\t责任人\t事项数")
	for _, lane := range h.Lanes {
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\n", lane.Name, lane.ResponsibleRole, lane.AssigneeID, len(lane.ItemIDs))
	}
	_ = w.Flush()

	w2 := tabwriter.NewWriter(&b, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w2, "\n[交接事项]")
	fmt.Fprintln(w2, "事项ID\t职责泳道\t责任人\t状态\t标题")
	for i := range h.Items {
		it := &h.Items[i]
		title := it.Title
		if len([]rune(title)) > 28 {
			title = string([]rune(title)[:28]) + "…"
		}
		extra := ""
		if it.Receipt != nil {
			extra = " 回执=" + it.Receipt.ID + "(验签" + boolCN(it.Receipt.Verify()) + ")"
		}
		if it.Status == ItemReturned {
			extra = " 退回至=" + it.ReturnedTo
		}
		fmt.Fprintf(w2, "%s\t%s\t%s\t%s\t%s%s\n",
			it.ID, it.LaneName, it.AssigneeID, StatusCN(it.Status), title, extra)
	}
	_ = w2.Flush()

	if pending := h.PendingItems(); len(pending) > 0 {
		ids := make([]string, 0, len(pending))
		for _, it := range pending {
			ids = append(ids, it.ID)
		}
		fmt.Fprintf(&b, "\n阻塞项（%d）：%s\n", len(pending), strings.Join(ids, ", "))
	} else if h.Status == HandoffActive {
		b.WriteString("\n全部事项已确认/审批，可执行 complete 闭环。\n")
	}
	return b.String()
}

// RenderEffective 渲染唯一生效记录。
func RenderEffective(ef *EffectiveFile) string {
	var b strings.Builder
	b.WriteString("唯一生效记录 effective-handoff.json\n")
	if len(ef.Records) == 0 {
		b.WriteString("（暂无生效记录）\n")
		return b.String()
	}
	w := tabwriter.NewWriter(&b, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "课程\t交接单\t幂等键\t接收人\t状态\t令牌")
	for courseID, rec := range ef.Records {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n",
			courseID, rec.HandoffID, rec.IdempotencyKey, rec.ToOwnerID, rec.Status, rec.Token)
	}
	_ = w.Flush()
	return b.String()
}

// RenderRevocations 渲染权限回收顺序与执行记录。
func RenderRevocations(rf *RevocationFile) string {
	var b strings.Builder
	b.WriteString("权限回收顺序 permission-revocations.json\n")
	order := make([]string, 0, len(rf.Order))
	for i, p := range rf.Order {
		order = append(order, fmt.Sprintf("%d.%s", i+1, p))
	}
	fmt.Fprintf(&b, "固定顺序：%s\n", strings.Join(order, " -> "))
	if len(rf.Steps) == 0 {
		b.WriteString("执行步骤：（暂无）\n")
	} else {
		w := tabwriter.NewWriter(&b, 0, 2, 2, ' ', 0)
		fmt.Fprintln(w, "序号\t用户\t权限\t顺序位\t状态\t操作人")
		for _, st := range rf.Steps {
			fmt.Fprintf(w, "%d\t%s\t%s\t%d\t%s\t%s\n",
				st.Seq, st.UserID, st.Permission, st.OrderIndex+1, st.Status, st.ActorID)
		}
		_ = w.Flush()
	}
	if len(rf.Returns) > 0 {
		fmt.Fprintf(&b, "\n失权自动退回（%d 项）：\n", len(rf.Returns))
		for _, r := range rf.Returns {
			fmt.Fprintf(&b, "- 交接单 %s 事项 %s -> 退回原负责人 %s（%s）\n",
				r.HandoffID, r.ItemID, r.ReturnedTo, r.Reason)
		}
	}
	return b.String()
}

// RenderConflicts 渲染冲突记录。
func RenderConflicts(cs []ConflictRecord) string {
	var b strings.Builder
	b.WriteString("冲突交接记录 conflicts.json\n")
	if len(cs) == 0 {
		b.WriteString("（暂无冲突）\n")
		return b.String()
	}
	w := tabwriter.NewWriter(&b, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "冲突号\t课程\t胜方交接\t败方键\t败方接收人\t来源")
	for _, c := range cs {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n",
			c.ID, c.CourseID, c.WinnerHandoff, c.LoserKey, c.IncomingToUser, c.LoserSource)
	}
	_ = w.Flush()
	return b.String()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func boolCN(ok bool) string {
	if ok {
		return "通过"
	}
	return "失败"
}
