package handover

import "fmt"

// Op 标识一个受范围校验的操作。
type Op string

const (
	OpApplyHandoff Op = "handoff.apply"
	OpConfirmItem  Op = "item.confirm"
	OpApproveItem  Op = "approval.approve"
	OpComplete     Op = "handoff.complete"
	OpRevoke       Op = "permission.revoke"
	OpQuery        Op = "handoff.query"
)

// AuthContext 携带操作校验所需的上下文对象。
type AuthContext struct {
	Course    *Course
	Recipient *User // 交接接收人（申请交接时）
	Handoff   *Handoff
	Item      *HandoffItem
}

// Authorize 用 Go 1.24 标准库实现的角色/权限矩阵校验操作范围。
// 所有规则均为纯函数式判断，便于单元测试与 go vet 校验。
func Authorize(op Op, actor *User, ctx AuthContext) error {
	if actor == nil {
		return &ScopeError{Op: string(op), Actor: "<none>", Reason: "操作人不存在"}
	}
	if !actor.Active {
		return &ScopeError{Op: string(op), Actor: actor.ID, Reason: "操作人已停用"}
	}
	switch op {
	case OpQuery:
		return nil
	case OpApplyHandoff:
		return authorizeApply(actor, ctx)
	case OpConfirmItem:
		return authorizeConfirm(actor, ctx)
	case OpApproveItem:
		return authorizeApprove(actor, ctx)
	case OpComplete:
		return authorizeComplete(actor, ctx)
	case OpRevoke:
		if !actor.HasRole("admin") && !actor.HasPermission(PermAdmin) {
			return &ScopeError{Op: string(op), Actor: actor.ID, Reason: "仅管理员可回收权限"}
		}
		return nil
	default:
		return &ScopeError{Op: string(op), Actor: actor.ID, Reason: fmt.Sprintf("未知操作 %q", op)}
	}
}

func authorizeApply(actor *User, ctx AuthContext) error {
	if ctx.Course == nil {
		return &ScopeError{Op: string(OpApplyHandoff), Actor: actor.ID, Reason: "课程不存在"}
	}
	if !actor.HasPermission(PermCourseOwner) {
		return &ScopeError{Op: string(OpApplyHandoff), Actor: actor.ID, Reason: "发起人不持有 course.owner 权限"}
	}
	if ctx.Course.OwnerID != actor.ID {
		return &ScopeError{Op: string(OpApplyHandoff), Actor: actor.ID,
			Reason: fmt.Sprintf("仅课程当前负责人 %s 可发起交接", ctx.Course.OwnerID)}
	}
	if ctx.Recipient == nil {
		return &ScopeError{Op: string(OpApplyHandoff), Actor: actor.ID, Reason: "接收人不存在"}
	}
	if !ctx.Recipient.Active {
		return &ScopeError{Op: string(OpApplyHandoff), Actor: actor.ID, Reason: "接收人已停用，不能接收交接"}
	}
	if !ctx.Recipient.HasPermission(PermCourseOwner) {
		return &ScopeError{Op: string(OpApplyHandoff), Actor: actor.ID,
			Reason: "接收人未被授予 course.owner，不能成为课程负责人"}
	}
	if ctx.Recipient.ID == actor.ID {
		return &ScopeError{Op: string(OpApplyHandoff), Actor: actor.ID, Reason: "不能向自己交接"}
	}
	return nil
}

func authorizeConfirm(actor *User, ctx AuthContext) error {
	if ctx.Item == nil || ctx.Handoff == nil {
		return &ScopeError{Op: string(OpConfirmItem), Actor: actor.ID, Reason: "事项不存在"}
	}
	if ctx.Item.Category == DutyApproval {
		return &ScopeError{Op: string(OpConfirmItem), Actor: actor.ID,
			Reason: "审批事项必须通过 approve 签发回执，不能普通确认"}
	}
	if actor.ID != ctx.Item.AssigneeID {
		return &ScopeError{Op: string(OpConfirmItem), Actor: actor.ID,
			Reason: fmt.Sprintf("事项按职责指派给 %s（%s），仅该责任人可确认",
				ctx.Item.AssigneeID, ctx.Item.ResponsibleRole)}
	}
	required := PermMaterialWrite
	if ctx.Item.Category == DutyErrata {
		required = PermErrataReview
	}
	if !actor.HasPermission(required) {
		return &ScopeError{Op: string(OpConfirmItem), Actor: actor.ID,
			Reason: "责任人不持有该泳道所需权限 " + string(required)}
	}
	return nil
}

func authorizeApprove(actor *User, ctx AuthContext) error {
	if ctx.Item == nil || ctx.Handoff == nil {
		return &ScopeError{Op: string(OpApproveItem), Actor: actor.ID, Reason: "事项不存在"}
	}
	if ctx.Item.Category != DutyApproval {
		return &ScopeError{Op: string(OpApproveItem), Actor: actor.ID, Reason: "仅审批事项可签发审批回执"}
	}
	if !actor.HasPermission(PermApprovalApprove) {
		return &ScopeError{Op: string(OpApproveItem), Actor: actor.ID, Reason: "审批人不持有 approval.approve 权限"}
	}
	if actor.ID != ctx.Item.AssigneeID {
		return &ScopeError{Op: string(OpApproveItem), Actor: actor.ID,
			Reason: fmt.Sprintf("审批事项按职责指派给 %s，仅该审批人可签发", ctx.Item.AssigneeID)}
	}
	return nil
}

func authorizeComplete(actor *User, ctx AuthContext) error {
	if ctx.Handoff == nil {
		return &ScopeError{Op: string(OpComplete), Actor: actor.ID, Reason: "交接单不存在"}
	}
	if actor.ID != ctx.Handoff.FromOwnerID && actor.ID != ctx.Handoff.ToOwnerID &&
		!actor.HasRole("admin") {
		return &ScopeError{Op: string(OpComplete), Actor: actor.ID,
			Reason: "仅原负责人、接收人或管理员可闭环交接"}
	}
	return nil
}

// CanTransitionItem 是事项状态机：只允许规定的迁移，其余一律拒绝。
func CanTransitionItem(from, to ItemStatus) bool {
	switch from {
	case ItemPending:
		return to == ItemConfirmed || to == ItemApproved || to == ItemReturned
	case ItemConfirmed:
		return false // 已确认不可回退（退回只针对未确认项）
	case ItemApproved:
		return false // 审批回执永久保留
	case ItemReturned:
		return false
	}
	return false
}
