package groupdep

import (
	"fmt"
	"sort"
	"strings"
)

const separator64 = "================================================================"

// UsageText 与 CLI 帮助输出保持一致。
const UsageText = `groupdep — 学生退选后的组内依赖逐项拆分工具

用法:
  groupdep <命令> [-dir data] [-now RFC3339] [参数]

命令:
  seed                                       写入本地 mock.json
  withdraw -student ID                       记录退选并生成 checklist.json
  impact   -student ID [-out FILE]           输出受影响成员/任务/笔记
  check    <动作> <note:ID|task:ID> -as ID   查看/代办权限判定
  resolve  keep|archive ID [ID...]           保留或归档依赖项
  resolve  transfer ID -to ID [-key KEY]     发起移交请求
  confirm  -transfer TR-ID -as ID            接收人确认移交
  verify   [-out FILE]                       门禁核验（BLOCKED 时退出 1）
  destinations [-json]                       原权限去向台账
  transfers                                   移交台账
  notifications                               通知 outbox

动作: view, edit, comment, complete, assign
`

// RenderImpactText 渲染影响分析的纯文本报告（不含 -out 写入提示行）。
func RenderImpactText(r *ImpactReport) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("退选影响分析 — 学生 %s（%s）\n", r.StudentID, r.StudentName))
	b.WriteString(fmt.Sprintf("小组 %s | 拆分项 %d（任务相关 %d / 笔记相关 %d）\n",
		r.GroupID, r.Summary.Items, r.Summary.TaskItems, r.Summary.NoteItems))
	b.WriteString(separator64 + "\n\n")

	b.WriteString("[逐项拆分的依赖关系]\n")
	for _, it := range r.Items {
		b.WriteString(fmt.Sprintf("● %s [%s] %s《%s》\n", it.ID, it.Kind, it.ResourceType, it.ResourceID))
		b.WriteString("    关系: " + it.Edge + "\n")
		b.WriteString("    细节: " + it.Detail + "\n")
		if it.OriginalGrant != nil {
			b.WriteString(fmt.Sprintf("    原权限/归属: %s = %s（去向追踪键 PD-%s）\n",
				it.OriginalGrant.MemberID, it.OriginalGrant.Role, it.ID))
		}
	}

	b.WriteString("\n[受影响成员]\n")
	for _, m := range r.AffectedMembers {
		b.WriteString(fmt.Sprintf("- %s %s（%s/%s）\n", m.ID, m.Name, m.Role, m.Status))
		for _, reason := range m.Reasons {
			b.WriteString("    · " + reason + "\n")
		}
	}

	b.WriteString("\n[受影响任务]\n")
	for _, t := range r.AffectedTasks {
		label := "直接负责"
		if t.DependencyDepth > 0 {
			label = fmt.Sprintf("传递依赖 %d 跳", t.DependencyDepth)
		}
		b.WriteString(fmt.Sprintf("- %s《%s》[%s] 负责人 %s（%s）\n",
			t.ID, t.Title, t.Status, t.AssigneeID, label))
		b.WriteString("    依赖链: " + joinPath(t.DependencyPath) + "\n")
	}

	b.WriteString("\n[受影响共享笔记]\n")
	for _, n := range r.AffectedNotes {
		b.WriteString(fmt.Sprintf("- %s《%s》[%s] 作者 %s\n", n.ID, n.Title, n.Status, n.AuthorID))
		for _, reason := range n.Reasons {
			b.WriteString("    · " + reason + "\n")
		}
	}

	b.WriteString(fmt.Sprintf("\n汇总: 拆分项 %d | 受影响成员 %d | 受影响任务 %d（其中传递依赖 %d）| 受影响笔记 %d\n",
		r.Summary.Items, r.Summary.AffectedMembers, r.Summary.AffectedTasks,
		r.Summary.TransitiveTasks, r.Summary.AffectedNotes))
	return b.String()
}

// RenderVerifyText 渲染门禁报告文本。
func RenderVerifyText(c *Checklist, d *DispositionLedger, t *TransferLedger, r *VerifyReport) string {
	disp := dispositionIndex(d)
	trByID := map[string]Transfer{}
	for _, tr := range t.Transfers {
		trByID[tr.ID] = tr
	}
	var b strings.Builder
	b.WriteString("退选依赖拆分门禁报告（数据来源：目录下 JSON 台账）\n")
	b.WriteString(separator64 + "\n")
	b.WriteString(fmt.Sprintf("退选学生: %s | 拆分项 %d | 已处置 %d（保留 %d / 归档 %d / 移交 %d）\n",
		r.StudentID, r.TotalItems, r.ResolvedItems, r.KeepCount, r.ArchiveCount, r.TransferCount))
	b.WriteString(fmt.Sprintf("移交: 待确认 %d / 已确认 %d | 阻塞的原权限去向 %d | 已完成内容保持 %d 项 | 通知 %d 条\n",
		r.PendingTransfers, r.ConfirmedTransfers, r.BlockingDestinations, r.CompletedPreserved, r.NotificationCount))
	b.WriteString("\n[逐项处置状态]\n")
	for _, it := range c.Items {
		mark := "○"
		status := "未处置（阻塞）"
		if dp, ok := disp[it.ID]; ok {
			mark = "●"
			switch dp.Action {
			case "keep":
				status = "保留（依赖关系与原权限原地保留）"
			case "archive":
				status = "归档（ACL 原权限快照保留，写操作冻结）"
			case "transfer":
				if tr, exists := trByID[dp.TransferID]; exists {
					if tr.Status == "confirmed" {
						status = fmt.Sprintf("移交 → %s [%s] 已确认，权限已移动", tr.ToMemberID, tr.ID)
					} else {
						status = fmt.Sprintf("移交 → %s [%s] 待接收人确认（接收人仅可查看）", tr.ToMemberID, tr.ID)
					}
				} else {
					status = "移交（台账缺失）"
				}
			}
		}
		b.WriteString(fmt.Sprintf("%s %s %s《%s》: %s\n", mark, it.ID, it.ResourceType, it.ResourceID, status))
	}

	b.WriteString("\n[阻塞项 blockers]\n")
	if len(r.Blockers) == 0 {
		b.WriteString("  （无）所有依赖项已逐项处置，移交均已确认，原权限去向均已落地。\n")
	} else {
		for _, bl := range r.Blockers {
			b.WriteString(fmt.Sprintf("  ! [%s] %s\n", bl.Code, bl.Message))
		}
	}
	b.WriteString("\n[门禁 verify]\n")
	b.WriteString("VERIFY_RESULT=" + r.Result + "\n")
	return b.String()
}

// RenderDestinations 渲染原权限去向台账。
func RenderDestinations(l *PermissionDestinationLedger) string {
	var b strings.Builder
	b.WriteString("原权限去向（permission-destinations.json）\n")
	for _, pd := range l.Destinations {
		tag := pd.State
		if pd.Kind != "" {
			tag = pd.State + "/" + pd.Kind
		}
		b.WriteString(fmt.Sprintf("- %s [%s] 项 %s | %s %s 的原权限 %s=%s → %s\n",
			pd.ID, tag, pd.ItemID, pd.ResourceType, pd.ResourceID, pd.MemberID, pd.Role, pd.Resolution))
	}
	return b.String()
}

// RenderTransfers 渲染移交请求台账。
func RenderTransfers(l *TransferLedger) string {
	var b strings.Builder
	b.WriteString("移交请求台账（transfers.json）\n")
	for _, tr := range l.Transfers {
		b.WriteString(fmt.Sprintf("- %s [%s] 幂等键=%s\n", tr.ID, tr.Status, tr.IdempotencyKey))
		line := fmt.Sprintf("    项 %s | %s %s | %s → %s | 角色 %s | 创建 %s",
			tr.ItemID, tr.ResourceType, tr.ResourceID, tr.FromMemberID, tr.ToMemberID, tr.Role, tr.CreatedAt)
		if tr.Status == "confirmed" && tr.ConfirmedAt != "" {
			line += " | 确认 " + tr.ConfirmedAt
		}
		if tr.DuplicateSubmissions > 0 {
			line += fmt.Sprintf(" | 重复提交 %d 次（未重复通知/删除）", tr.DuplicateSubmissions)
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

// RenderNotifications 渲染通知 outbox：先请求通知后确认通知，
// 每组内按移交单的创建顺序排列（与去重键唯一台账一致）。
func RenderNotifications(n *NotificationLedger, t *TransferLedger) string {
	transferOrder := map[string]int{}
	for i, tr := range t.Transfers {
		transferOrder[tr.ID] = i
	}
	notifs := append([]Notification(nil), n.Notifications...)
	sort.SliceStable(notifs, func(i, j int) bool {
		ki := kindOrder(notifs[i].Kind)
		kj := kindOrder(notifs[j].Kind)
		if ki != kj {
			return ki < kj
		}
		oi, oki := transferOrder[notifs[i].TransferID]
		oj, okj := transferOrder[notifs[j].TransferID]
		if oki && okj && oi != oj {
			return oi < oj
		}
		return notifs[i].ID < notifs[j].ID
	})
	var b strings.Builder
	b.WriteString("通知 outbox（notifications.json，按去重键唯一）\n")
	for _, nt := range notifs {
		b.WriteString(fmt.Sprintf("- %s [%s] → %s | %s\n", nt.ID, nt.Kind, nt.RecipientID, nt.TransferID))
		b.WriteString("    " + nt.Message + "\n")
	}
	return b.String()
}

func kindOrder(kind string) int {
	switch kind {
	case "transfer-requested":
		return 0
	case "transfer-confirmed":
		return 1
	default:
		return 2
	}
}
