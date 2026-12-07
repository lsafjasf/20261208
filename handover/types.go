// Package handover 实现课程负责人交接的职责拆分、幂等生效、
// 未确认阻塞、权限回收自动退回与跨进程唯一生效等规则。
//
// 仅使用 Go 1.24 标准库，不依赖任何第三方模块。
package handover

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
)

// DutyCategory 是交接事项的职责分类：未做素材、待处理勘误、审批事项。
type DutyCategory string

const (
	DutyMaterial DutyCategory = "material" // 未做素材
	DutyErrata   DutyCategory = "errata"   // 待处理勘误
	DutyApproval DutyCategory = "approval" // 审批事项
)

// ItemStatus 描述单个交接事项的生命周期状态。
type ItemStatus string

const (
	ItemPending   ItemStatus = "pending"   // 未确认，持续阻塞交接闭环
	ItemConfirmed ItemStatus = "confirmed" // 责任角色已确认接收/处理
	ItemApproved  ItemStatus = "approved"  // 审批事项已通过并留存回执
	ItemReturned  ItemStatus = "returned"  // 接收人失权后自动退回原负责人
)

// HandoffStatus 描述整张交接单的状态。
type HandoffStatus string

const (
	HandoffActive    HandoffStatus = "active"    // 交接生效中，事项尚未全部闭环
	HandoffCompleted HandoffStatus = "completed" // 全部事项确认/审批完成
	HandoffReturned  HandoffStatus = "returned"  // 接收人权限被回收，未确认项已退回
)

// EffectiveStatus 是唯一生效记录中该交接的生效状态。
const (
	EffectiveActive     = "active"
	EffectiveCompleted  = "completed"
	EffectiveRolledBack = "rolled_back"
)

// Permission 是课程交接场景内受校验的操作权限。
type Permission string

const (
	PermCourseOwner     Permission = "course.owner"     // 课程负责人
	PermCourseRead      Permission = "course.read"      // 课程只读访问
	PermMaterialWrite   Permission = "material.write"   // 素材制作
	PermErrataReview    Permission = "errata.review"    // 勘误校对
	PermApprovalApprove Permission = "approval.approve" // 审批签发
	PermAdmin           Permission = "admin"            // 组织/权限管理
)

// RevocationOrder 是接收人权限回收的固定顺序：
// 先回收分职责授权（审批 -> 勘误 -> 素材），再回收课程负责人角色，最后回收访问权。
// 该顺序会原样写入 permission-revocations.json。
var RevocationOrder = []Permission{
	PermApprovalApprove,
	PermErrataReview,
	PermMaterialWrite,
	PermCourseOwner,
	PermCourseRead,
}

// 领域错误：调用方可用 errors.Is 判定具体失败原因。
var (
	ErrNotFound       = errors.New("handover: 记录不存在")
	ErrInvalidScope   = errors.New("handover: 操作超出允许范围")
	ErrUnknownDuty    = errors.New("handover: 未知职责分类，禁止整包交接")
	ErrBulkPackage    = errors.New("handover: 交接事项未按职责拆分")
	ErrItemNotPending = errors.New("handover: 事项不是待确认状态")
	ErrItemsPending   = errors.New("handover: 仍有未确认事项，交接不能闭环")
	ErrConflict       = errors.New("handover: 冲突交接任务，已有唯一生效记录")
	ErrLockBusy       = errors.New("handover: 交接锁被其他进程占用")
	ErrInvalidRequest = errors.New("handover: 交接请求不完整")
)

// User 是本地 mock 组织中的用户。
type User struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Roles       []string     `json:"roles"`
	Permissions []Permission `json:"permissions"`
	Active      bool         `json:"active"`
}

// HasPermission 判断用户是否持有某权限。
func (u *User) HasPermission(p Permission) bool {
	if u == nil {
		return false
	}
	for _, got := range u.Permissions {
		if got == p {
			return true
		}
	}
	return false
}

// HasRole 判断用户是否拥有某角色。
func (u *User) HasRole(role string) bool {
	if u == nil {
		return false
	}
	for _, got := range u.Roles {
		if got == role {
			return true
		}
	}
	return false
}

// Course 是被交接的课程。
type Course struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	OwnerID string `json:"owner_id"`
}

// Org 是本地 mock 注入的组织名册（用户 + 课程），持久化到 org.json。
type Org struct {
	Courses []Course `json:"courses"`
	Users   []User   `json:"users"`
}

// UserByID 按 ID 查找用户。
func (o *Org) UserByID(id string) (*User, bool) {
	for i := range o.Users {
		if o.Users[i].ID == id {
			return &o.Users[i], true
		}
	}
	return nil, false
}

// CourseByID 按 ID 查找课程。
func (o *Org) CourseByID(id string) (*Course, bool) {
	for i := range o.Courses {
		if o.Courses[i].ID == id {
			return &o.Courses[i], true
		}
	}
	return nil, false
}

// UserWithRole 返回第一个拥有指定角色的在岗用户，作为该职责泳道的责任人。
func (o *Org) UserWithRole(role string) (*User, bool) {
	for i := range o.Users {
		u := &o.Users[i]
		if u.Active && u.HasRole(role) {
			return u, true
		}
	}
	return nil, false
}

// WorkTask 是 mock / 调用方注入的原始交接事项，自带职责分类。
type WorkTask struct {
	ID       string       `json:"id"`
	Category DutyCategory `json:"category"`
	Title    string       `json:"title"`
	Detail   string       `json:"detail,omitempty"`
	Role     string       `json:"role,omitempty"`
}

// HandoffRequest 是一次交接申请；Key 为幂等键，为空时按内容派生。
type HandoffRequest struct {
	Key      string     `json:"key,omitempty"`
	Source   string     `json:"source,omitempty"` // 注入来源，如 local-mock:conflict-A
	CourseID string     `json:"course_id"`
	FromID   string     `json:"from_owner_id"`
	ToID     string     `json:"to_owner_id"`
	Tasks    []WorkTask `json:"tasks"`
}

// Receipt 是已完成审批的回执，哈希绑定审批关键要素，权限回收后仍保留可验。
type Receipt struct {
	ID         string    `json:"id"`
	HandoffID  string    `json:"handoff_id"`
	ItemID     string    `json:"item_id"`
	ApproverID string    `json:"approver_id"`
	Decision   string    `json:"decision"`
	Comment    string    `json:"comment,omitempty"`
	ApprovedAt time.Time `json:"approved_at"`
	Hash       string    `json:"hash"`
}

// receiptCanonical 生成回执哈希的规范化字符串。
func receiptCanonical(r *Receipt) string {
	return r.ID + "|" + r.HandoffID + "|" + r.ItemID + "|" +
		r.ApproverID + "|" + r.Decision + "|" + r.Comment + "|" +
		r.ApprovedAt.UTC().Format(time.RFC3339Nano)
}

// NewReceipt 创建带哈希的审批回执。
func NewReceipt(id, handoffID, itemID, approverID, comment string, at time.Time) *Receipt {
	r := &Receipt{
		ID:         id,
		HandoffID:  handoffID,
		ItemID:     itemID,
		ApproverID: approverID,
		Decision:   "approved",
		Comment:    comment,
		ApprovedAt: at.UTC(),
	}
	sum := sha256.Sum256([]byte(receiptCanonical(r)))
	r.Hash = hex.EncodeToString(sum[:])
	return r
}

// Verify 校验回执哈希是否与内容一致。
func (r *Receipt) Verify() bool {
	if r == nil || r.Hash == "" {
		return false
	}
	sum := sha256.Sum256([]byte(receiptCanonical(r)))
	return hex.EncodeToString(sum[:]) == r.Hash
}
