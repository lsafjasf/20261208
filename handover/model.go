package handover

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Lane 是按职责拆开后的一条泳道（素材 / 勘误 / 审批）。
type Lane struct {
	Category        DutyCategory `json:"category"`
	Name            string       `json:"name"`
	ResponsibleRole string       `json:"responsible_role"`
	AssigneeID      string       `json:"assignee_id"`
	ItemIDs         []string     `json:"item_ids"`
}

// HandoffItem 是交接单中的一个事项，携带职责路由与状态轨迹。
type HandoffItem struct {
	ID              string       `json:"id"`
	Category        DutyCategory `json:"category"`
	LaneName        string       `json:"lane_name"`
	Title           string       `json:"title"`
	Detail          string       `json:"detail,omitempty"`
	ResponsibleRole string       `json:"responsible_role"`
	AssigneeID      string       `json:"assignee_id"`
	Status          ItemStatus   `json:"status"`
	ConfirmBy       string       `json:"confirm_by,omitempty"`
	ConfirmAt       *time.Time   `json:"confirm_at,omitempty"`
	ReturnedTo      string       `json:"returned_to,omitempty"`
	ReturnReason    string       `json:"return_reason,omitempty"`
	ReturnAt        *time.Time   `json:"return_at,omitempty"`
	Receipt         *Receipt     `json:"receipt,omitempty"`
}

// Pending 报告事项是否仍未确认。
func (it *HandoffItem) Pending() bool { return it.Status == ItemPending }

// Handoff 是一张完整的课程负责人交接单。
type Handoff struct {
	ID             string        `json:"id"`
	IdempotencyKey string        `json:"idempotency_key"`
	Source         string        `json:"source,omitempty"`
	CourseID       string        `json:"course_id"`
	CourseTitle    string        `json:"course_title"`
	FromOwnerID    string        `json:"from_owner_id"`
	FromOwnerName  string        `json:"from_owner_name"`
	ToOwnerID      string        `json:"to_owner_id"`
	ToOwnerName    string        `json:"to_owner_name"`
	Lanes          []Lane        `json:"lanes"`
	Items          []HandoffItem `json:"items"`
	Status         HandoffStatus `json:"status"`
	CreatedAt      time.Time     `json:"created_at"`
	UpdatedAt      time.Time     `json:"updated_at"`
	CompletedAt    *time.Time    `json:"completed_at,omitempty"`
	AppliedPID     int           `json:"applied_pid"`
}

// ItemByID 在交接单内查找事项。
func (h *Handoff) ItemByID(id string) *HandoffItem {
	for i := range h.Items {
		if h.Items[i].ID == id {
			return &h.Items[i]
		}
	}
	return nil
}

// PendingItems 返回所有仍未确认的事项。
func (h *Handoff) PendingItems() []*HandoffItem {
	var out []*HandoffItem
	for i := range h.Items {
		if h.Items[i].Pending() {
			out = append(out, &h.Items[i])
		}
	}
	return out
}

// EffectiveRecord 是唯一生效记录文件中的一条（按课程唯一）。
type EffectiveRecord struct {
	CourseID       string    `json:"course_id"`
	HandoffID      string    `json:"handoff_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	FromOwnerID    string    `json:"from_owner_id"`
	ToOwnerID      string    `json:"to_owner_id"`
	Status         string    `json:"status"`
	Token          string    `json:"token"`
	AppliedAt      time.Time `json:"applied_at"`
	AppliedPID     int       `json:"applied_pid"`
}

// EffectiveFile 是 effective-handoff.json 的根结构：每门课程至多一条生效记录。
type EffectiveFile struct {
	Records map[string]EffectiveRecord `json:"records"`
}

// RevocationStep 是权限回收顺序中的一个已执行步骤。
type RevocationStep struct {
	Seq        int        `json:"seq"`
	UserID     string     `json:"user_id"`
	Permission Permission `json:"permission"`
	OrderIndex int        `json:"order_index"`
	Status     string     `json:"status"` // revoked | not_held
	ActorID    string     `json:"actor_id"`
	At         time.Time  `json:"at"`
}

// ReturnRecord 记录一次“失权后未确认事项自动退回原负责人”。
type ReturnRecord struct {
	HandoffID  string    `json:"handoff_id"`
	ItemID     string    `json:"item_id"`
	UserID     string    `json:"revoked_user"`
	ReturnedTo string    `json:"returned_to"`
	Reason     string    `json:"reason"`
	At         time.Time `json:"at"`
}

// RevocationFile 是 permission-revocations.json 的根结构：
// Order 保存固定回收顺序，Steps 保存按序执行记录，Returns 保存自动退回记录。
type RevocationFile struct {
	Order   []Permission     `json:"order"`
	Steps   []RevocationStep `json:"steps"`
	Returns []ReturnRecord   `json:"returns"`
}

// ConflictRecord 记录一次被唯一生效规则拦截的冲突交接任务。
type ConflictRecord struct {
	ID             string    `json:"id"`
	CourseID       string    `json:"course_id"`
	WinnerHandoff  string    `json:"winner_handoff_id"`
	WinnerKey      string    `json:"winner_key"`
	LoserKey       string    `json:"loser_key"`
	LoserSource    string    `json:"loser_source"`
	ExistingToUser string    `json:"existing_to_owner"`
	IncomingToUser string    `json:"incoming_to_owner"`
	Source         string    `json:"source"`
	PID            int       `json:"pid"`
	At             time.Time `json:"at"`
}

// ConflictError 表示冲突交接落败，携带胜方与败方信息。
type ConflictError struct {
	CourseID      string
	WinnerHandoff string
	WinnerKey     string
	LoserKey      string
	Record        ConflictRecord
}

func (e *ConflictError) Error() string {
	return ErrConflict.Error() + ": course=" + e.CourseID +
		" winner=" + e.WinnerHandoff + " loser-key=" + e.LoserKey
}

func (e *ConflictError) Unwrap() error { return ErrConflict }

// PendingError 列出阻塞闭环的未确认事项。
type PendingError struct {
	HandoffID string
	ItemIDs   []string
}

func (e *PendingError) Error() string {
	return ErrItemsPending.Error() + ": handoff=" + e.HandoffID +
		" items=" + strings.Join(e.ItemIDs, ",")
}

func (e *PendingError) Unwrap() error { return ErrItemsPending }

// ScopeError 表示操作超出 Go 1.24 标准库校验的操作范围。
type ScopeError struct {
	Op     string
	Actor  string
	Reason string
}

func (e *ScopeError) Error() string {
	return ErrInvalidScope.Error() + ": op=" + e.Op + " actor=" + e.Actor + " reason=" + e.Reason
}

func (e *ScopeError) Unwrap() error { return ErrInvalidScope }

// Event 是追加式事件台账 events.jsonl 中的一行。
type Event struct {
	Seq     int            `json:"seq"`
	Time    time.Time      `json:"time"`
	Type    string         `json:"type"`
	Handoff string         `json:"handoff,omitempty"`
	Actor   string         `json:"actor,omitempty"`
	Detail  map[string]any `json:"detail,omitempty"`
}

// deriveKey 对请求的规范化内容做 SHA-256，得到稳定幂等键。
func deriveKey(req HandoffRequest) string {
	type taskKey struct {
		ID       string       `json:"id"`
		Category DutyCategory `json:"category"`
		Title    string       `json:"title"`
		Role     string       `json:"role"`
	}
	tasks := make([]taskKey, 0, len(req.Tasks))
	for _, t := range req.Tasks {
		tasks = append(tasks, taskKey{t.ID, t.Category, t.Title, t.Role})
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].ID < tasks[j].ID })
	payload := struct {
		Course string    `json:"course"`
		From   string    `json:"from"`
		To     string    `json:"to"`
		Tasks  []taskKey `json:"tasks"`
	}{req.CourseID, req.FromID, req.ToID, tasks}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return "derived-" + hex.EncodeToString(sum[:])[:16]
}

// handoffIDFromKey 由幂等键派生可读交接单号，保证同一请求 ID 稳定。
func handoffIDFromKey(key string) string {
	sum := sha256.Sum256([]byte("handoff:" + key))
	return "HO-" + strings.ToUpper(hex.EncodeToString(sum[:])[:10])
}

// receiptID 生成回执号。
func receiptID(handoffID, itemID string) string {
	sum := sha256.Sum256([]byte("receipt:" + handoffID + ":" + itemID))
	return "RC-" + strings.ToUpper(hex.EncodeToString(sum[:])[:10])
}

// conflictID 生成冲突记录号。
func conflictID(key string, at time.Time) string {
	raw := key + "@" + at.UTC().Format(time.RFC3339Nano)
	sum := sha256.Sum256([]byte("conflict:" + raw))
	return "CF-" + strings.ToUpper(hex.EncodeToString(sum[:])[:10])
}

// tokenFor 生成唯一生效令牌。
func tokenFor(handoffID, key string, at time.Time) string {
	sum := sha256.Sum256([]byte("effective:" + handoffID + ":" + key + ":" +
		strconv.FormatInt(at.UnixNano(), 10)))
	return "ET-" + hex.EncodeToString(sum[:])[:16]
}
