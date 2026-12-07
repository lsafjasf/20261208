package groupdep

// 本文件定义本地 mock 与全部 JSON 台账的结构。
// 所有持久化文件都放在 -dir 指定的台账目录中，字段名与既有 JSON 台账保持一致。

// MockData 是本地 mock 提供的小组依赖关系快照。
type MockData struct {
	Group   Group    `json:"group"`
	Members []Member `json:"members"`
	Tasks   []Task   `json:"tasks"`
	Notes   []Note   `json:"notes"`
}

type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Member struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Role   string `json:"role"`   // student / teacher
	Status string `json:"status"` // active 等
}

type ACLGrant struct {
	MemberID string `json:"member_id"`
	Role     string `json:"role"` // note: admin/edit/read；task 原权限用 assignee
}

type Task struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Status          string   `json:"status"` // completed / in_progress / pending
	AssigneeID      string   `json:"assignee_id"`
	CollaboratorIDs []string `json:"collaborator_ids"`
	DependsOn       []string `json:"depends_on"`
}

type Note struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Status     string     `json:"status"`
	AuthorID   string     `json:"author_id"`
	ACL        []ACLGrant `json:"acl"`
	References []string   `json:"references"` // 引用的笔记 ID
	Tracking   []string   `json:"tracking"`   // 跟踪的任务 ID
}

// DependencyItem 是退选后逐项拆开的一条依赖关系（checklist 与 impact 共用）。
type DependencyItem struct {
	ID              string    `json:"id"`
	StudentID       string    `json:"student_id"`
	Kind            string    `json:"kind"`          // note-ownership/note-permission/note-reference/task-ownership/task-dependency
	ResourceType    string    `json:"resource_type"` // note/task
	ResourceID      string    `json:"resource_id"`
	ResourceTitle   string    `json:"resource_title"`
	Edge            string    `json:"edge"`
	Detail          string    `json:"detail"`
	CounterpartyIDs []string  `json:"counterparty_ids,omitempty"`
	OriginalGrant   *ACLGrant `json:"original_grant,omitempty"`
	OriginalOwnerID string    `json:"original_owner_id,omitempty"`
	SnapshotStatus  string    `json:"snapshot_status"`
}

type Withdrawal struct {
	ID              string `json:"id"`
	StudentID       string `json:"student_id"`
	GroupID         string `json:"group_id"`
	CreatedAt       string `json:"created_at"`
	AccountRetained bool   `json:"account_retained"`
}

type WithdrawalLedger struct {
	Withdrawals []Withdrawal `json:"withdrawals"`
}

// Checklist 是退选时生成的逐项拆分清单，其中 permission_destinations 是
// 当时 5 条原权限去向的初始阻塞快照；可变去向台账见 PermissionDestinationLedger。
type Checklist struct {
	WithdrawalID           string                  `json:"withdrawal_id"`
	StudentID              string                  `json:"student_id"`
	GroupID                string                  `json:"group_id"`
	CreatedAt              string                  `json:"created_at"`
	AccountRetained        bool                    `json:"account_retained"`
	Items                  []DependencyItem        `json:"items"`
	PermissionDestinations []PermissionDestination `json:"permission_destinations"`
}

type PermissionDestination struct {
	ID           string     `json:"id"`
	ItemID       string     `json:"item_id"`
	MemberID     string     `json:"member_id"`
	Role         string     `json:"role"`
	ResourceType string     `json:"resource_type"`
	ResourceID   string     `json:"resource_id"`
	State        string     `json:"state"`          // pending / resolved
	Kind         string     `json:"kind,omitempty"` // retained / archived / transferred
	Resolution   string     `json:"resolution"`
	Blocking     bool       `json:"blocking"`
	ACLSnapshot  []ACLGrant `json:"acl_snapshot,omitempty"` // 归档时的原 ACL 快照
	TransferID   string     `json:"transfer_id,omitempty"`
	CreatedAt    string     `json:"created_at"`
	UpdatedAt    string     `json:"updated_at"`
}

type PermissionDestinationLedger struct {
	Destinations []PermissionDestination `json:"destinations"`
}

type Disposition struct {
	ItemID         string `json:"item_id"`
	Action         string `json:"action"` // keep / archive / transfer
	ResourceType   string `json:"resource_type"`
	ResourceID     string `json:"resource_id"`
	SnapshotStatus string `json:"snapshot_status"`
	TransferID     string `json:"transfer_id,omitempty"`
	At             string `json:"at"`
}

type DispositionLedger struct {
	Items []Disposition `json:"items"`
}

type Transfer struct {
	ID                   string   `json:"id"`
	IdempotencyKey       string   `json:"idempotency_key"`
	ItemID               string   `json:"item_id"`
	ResourceType         string   `json:"resource_type"`
	ResourceID           string   `json:"resource_id"`
	FromMemberID         string   `json:"from_member_id"`
	ToMemberID           string   `json:"to_member_id"`
	Role                 string   `json:"role"`
	Status               string   `json:"status"` // pending / confirmed
	CreatedAt            string   `json:"created_at"`
	ConfirmedAt          string   `json:"confirmed_at,omitempty"`
	ConfirmedBy          string   `json:"confirmed_by,omitempty"`
	DuplicateSubmissions int      `json:"duplicate_submissions"`
	NotificationIDs      []string `json:"notification_ids"`
	Applied              bool     `json:"applied"`
}

type TransferLedger struct {
	Transfers []Transfer `json:"transfers"`
}

type Notification struct {
	ID          string `json:"id"`
	Key         string `json:"key"`
	Kind        string `json:"kind"` // transfer-requested / transfer-confirmed
	RecipientID string `json:"recipient_id"`
	TransferID  string `json:"transfer_id"`
	Message     string `json:"message"`
	CreatedAt   string `json:"created_at"`
}

type NotificationLedger struct {
	Notifications []Notification `json:"notifications"`
}

type Blocker struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	ItemID     string `json:"item_id,omitempty"`
	TransferID string `json:"transfer_id,omitempty"`
}

type VerifyReport struct {
	StudentID            string    `json:"student_id"`
	Result               string    `json:"result"` // BLOCKED / PASS
	TotalItems           int       `json:"total_items"`
	ResolvedItems        int       `json:"resolved_items"`
	KeepCount            int       `json:"keep_count"`
	ArchiveCount         int       `json:"archive_count"`
	TransferCount        int       `json:"transfer_count"`
	PendingTransfers     int       `json:"pending_transfers"`
	ConfirmedTransfers   int       `json:"confirmed_transfers"`
	BlockingDestinations int       `json:"blocking_destinations"`
	CompletedPreserved   int       `json:"completed_preserved"`
	NotificationCount    int       `json:"notification_count"`
	Blockers             []Blocker `json:"blockers"`
}
