package groupdep

import (
	"errors"
	"fmt"
	"strings"
)

// Check 对一次“查看/代办”请求做授权判定，返回可直接打印的 ALLOW 行；
// 拒绝时返回错误（CLI 统一加 groupdep: 前缀并以退出码 1 结束）。
func Check(st *Store, action, ref, actorID string) (string, error) {
	rtype, rid, ok := strings.Cut(ref, ":")
	if !ok || rtype == "" || rid == "" || action == "" || actorID == "" {
		return "", errors.New("用法: check <动作> <note:ID|task:ID> -as 成员ID")
	}
	if rtype != "note" && rtype != "task" {
		return "", fmt.Errorf("未知资源类型 %s", rtype)
	}

	mock, err := st.LoadMock()
	if err != nil {
		return "", err
	}
	if _, exists := mock.Member(actorID); !exists {
		return "", fmt.Errorf("未知成员 %s", actorID)
	}

	var note *Note
	var task *Task
	switch rtype {
	case "note":
		n, exists := mock.Note(rid)
		if !exists {
			return "", fmt.Errorf("未知资源 note:%s", rid)
		}
		note = n
	case "task":
		t, exists := mock.Task(rid)
		if !exists {
			return "", fmt.Errorf("未知资源 task:%s", rid)
		}
		task = t
	}

	disps, err := st.LoadDispositions()
	if err != nil {
		return "", err
	}
	transfers, err := st.LoadTransfers()
	if err != nil {
		return "", err
	}
	dests, err := st.LoadDestinations()
	if err != nil {
		return "", err
	}

	// 1) 移交确认前的接收人只读窗口：仅对该笔移交的接收人生效。
	if tr := pendingTransferForResource(transfers, rtype, rid); tr != nil && actorID == tr.ToMemberID {
		if action == "view" {
			return allowLine(action, rtype, rid, actorID), nil
		}
		return "", fmt.Errorf("移交尚未确认：接收人在确认前只能查看，不能代办（移交 %s：原关系方 %s → 接收人 %s，确认前接收人仅有查看权）",
			tr.ID, tr.FromMemberID, tr.ToMemberID)
	}

	// 2) 动作必须是该资源类型支持的动作。
	if !actionSupported(rtype, action) {
		return "", fmt.Errorf("未知操作 %s（支持 view/edit/comment/complete/assign）", action)
	}

	// 3) 归档材料写操作冻结，但原权限快照保留（查看仍按快照授权）。
	if isResourceArchived(disps, rtype, rid) && action != "view" {
		return "", fmt.Errorf("材料已归档，写操作冻结（%s %s）", rtype, rid)
	}

	// 4) 按“mock 基线 + 已确认移交的权限移动 + 归档快照”计算有效权限。
	switch rtype {
	case "note":
		acl := effectiveNoteACL(note, dests, transfers, rid)
		role := aclRoleFor(acl, actorID)
		switch action {
		case "view":
			if role == "" {
				return "", denyLine(action, rtype, rid, actorID)
			}
		case "edit", "comment":
			if roleRank(role) < roleRank("edit") {
				return "", denyLine(action, rtype, rid, actorID)
			}
		}
	case "task":
		assignee, collaborators := effectiveTaskOwnership(task, transfers, rid)
		switch action {
		case "view":
			if actorID != assignee && !containsID(collaborators, actorID) {
				return "", denyLine(action, rtype, rid, actorID)
			}
		case "complete", "assign":
			if actorID != assignee {
				return "", denyLine(action, rtype, rid, actorID)
			}
		}
	}
	return allowLine(action, rtype, rid, actorID), nil
}

func allowLine(action, rtype, rid, actor string) string {
	return fmt.Sprintf("ALLOW %s %s:%s as %s", action, rtype, rid, actor)
}

func denyLine(action, rtype, rid, actor string) error {
	return fmt.Errorf("无权 %s %s:%s as %s", action, rtype, rid, actor)
}

func actionSupported(rtype, action string) bool {
	switch rtype {
	case "task":
		return action == "view" || action == "complete" || action == "assign"
	case "note":
		return action == "view" || action == "edit" || action == "comment"
	}
	return false
}

func pendingTransferForResource(l *TransferLedger, rtype, rid string) *Transfer {
	for i := range l.Transfers {
		tr := &l.Transfers[i]
		if tr.Status != "pending" {
			continue
		}
		if tr.ResourceType == rtype && tr.ResourceID == rid {
			return tr
		}
	}
	return nil
}

func confirmedTransfersForResource(l *TransferLedger, rtype, rid string) []Transfer {
	var out []Transfer
	for _, tr := range l.Transfers {
		if tr.Status == "confirmed" && tr.ResourceType == rtype && tr.ResourceID == rid {
			out = append(out, tr)
		}
	}
	return out
}

func isResourceArchived(d *DispositionLedger, rtype, rid string) bool {
	for _, dp := range d.Items {
		if dp.Action == "archive" && dp.ResourceType == rtype && dp.ResourceID == rid {
			return true
		}
	}
	return false
}

// effectiveNoteACL 以归档快照或 mock ACL 为基线，再叠加已确认移交的授权移动：
// 原关系方的对应授权被移走，接收人获得同角色授权（就高不就低）。
func effectiveNoteACL(n *Note, dests *PermissionDestinationLedger, transfers *TransferLedger, noteID string) []ACLGrant {
	acl := append([]ACLGrant(nil), n.ACL...)
	for _, pd := range dests.Destinations {
		if pd.ResourceType == "note" && pd.ResourceID == noteID && pd.Kind == "archived" && len(pd.ACLSnapshot) > 0 {
			acl = append([]ACLGrant(nil), pd.ACLSnapshot...)
			break
		}
	}
	for _, tr := range confirmedTransfersForResource(transfers, "note", noteID) {
		acl = moveGrant(acl, tr.FromMemberID, tr.ToMemberID, tr.Role)
	}
	return acl
}

func effectiveTaskOwnership(t *Task, transfers *TransferLedger, taskID string) (string, []string) {
	assignee := t.AssigneeID
	collabs := append([]string(nil), t.CollaboratorIDs...)
	for _, tr := range confirmedTransfersForResource(transfers, "task", taskID) {
		if tr.Role != "assignee" {
			continue
		}
		assignee = tr.ToMemberID
	}
	return assignee, collabs
}

// moveGrant 把 from 的指定角色授权移动给 to：移除 from 的该授权，
// 为 to 写入/升级到该角色（权限移动而非复制，原关系方不再持有该去向权限）。
func moveGrant(acl []ACLGrant, from, to, role string) []ACLGrant {
	out := make([]ACLGrant, 0, len(acl)+1)
	for _, g := range acl {
		if g.MemberID == from && g.Role == role {
			continue
		}
		out = append(out, g)
	}
	existing := -1
	for i := range out {
		if out[i].MemberID == to {
			existing = i
			break
		}
	}
	if existing >= 0 {
		if roleRank(role) > roleRank(out[existing].Role) {
			out[existing].Role = role
		}
	} else {
		out = append(out, ACLGrant{MemberID: to, Role: role})
	}
	return out
}

func aclRoleFor(acl []ACLGrant, memberID string) string {
	for _, g := range acl {
		if g.MemberID == memberID {
			return g.Role
		}
	}
	return ""
}
