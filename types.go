// Package feedback 实现问卷反馈的本地分析引擎：多义词本地展开、编码与样本
// 权重同步、答卷撤回、分组增量重算，以及撤回时点/改码理由/重算范围的 JSON 留痕。
package feedback

import (
	"errors"
	"time"
)

// 引擎返回的可判定错误，调用方可用 errors.Is 区分具体原因。
var (
	ErrNotFound       = errors.New("feedback: response not found")
	ErrAlreadyDone    = errors.New("feedback: response already withdrawn")
	ErrGroupLocked    = errors.New("feedback: group is locked")
	ErrPersonBlocked  = errors.New("feedback: person is blocked after withdrawal")
	ErrEmptyID        = errors.New("feedback: response id must not be empty")
	ErrEmptyResponse  = errors.New("feedback: response text must not be empty")
	ErrEmptyPerson    = errors.New("feedback: person id must not be empty")
	ErrEmptyGroup     = errors.New("feedback: group id must not be empty")
	ErrEmptyReason    = errors.New("feedback: reason must not be empty")
	ErrUnknownVersion = errors.New("feedback: unknown coding table version")
)

// Clock 抽象时间来源，测试可注入固定时钟；生产环境使用 WallClock。
type Clock interface {
	Now() time.Time
}

// WallClock 直接返回系统当前时间。
type WallClock struct{}

// Now 返回当前墙钟时间（UTC）。
func (WallClock) Now() time.Time { return time.Now().UTC() }

// Withdrawal 记录一次撤回的留痕信息，撤回时点长期保留。
type Withdrawal struct {
	ResponseID string    `json:"responseId"`
	PersonID   string    `json:"personId"`
	GroupID    string    `json:"groupId"`
	At         time.Time `json:"at"`
	Reason     string    `json:"reason,omitempty"`
}

// Coding 是一条答卷在某个主题模型版本下的编码结果。
// 改码与模型升级都会追加新版本，旧编码始终保留可回看。
type Coding struct {
	Version       string    `json:"version"`
	Topic         string    `json:"topic"`
	Sentiment     string    `json:"sentiment"`
	ExpandedTerms []string  `json:"expandedTerms"`
	Reason        string    `json:"reason"`
	At            time.Time `json:"at"`
}

// Response 是一份问卷答卷。撤回后 Active 置为 false 并移出权重表与所有
// 统计（不再多算一个人），但实体与编码历史保留可回看；Withdrawals 中保留
// 撤回时点，且该人员永久禁止重新进入汇总。
type Response struct {
	ID        string    `json:"id"`
	PersonID  string    `json:"personId"`
	GroupID   string    `json:"groupId"`
	Text      string    `json:"text"`
	Weight    float64   `json:"weight"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"createdAt"`
	Codings   []Coding  `json:"codings"`
}

// CurrentCoding 返回最新一版编码；没有编码时返回零值与 false。
func (r *Response) CurrentCoding() (Coding, bool) {
	if len(r.Codings) == 0 {
		return Coding{}, false
	}
	return r.Codings[len(r.Codings)-1], true
}

// GroupStats 是单个分组在当前编码表下的汇总值。
// Headcount 按去重人员计数，撤回后必须随之减少，避免多算一个人。
type GroupStats struct {
	GroupID       string             `json:"groupId"`
	Headcount     int                `json:"headcount"`
	ResponseCount int                `json:"responseCount"`
	WeightTotal   float64            `json:"weightTotal"`
	Topics        map[string]float64 `json:"topics"`
	Sentiments    map[string]float64 `json:"sentiments"`
}

// GroupState 记录分组锁定状态。锁定组不参与任何重算，保留冻结快照。
type GroupState struct {
	Locked bool `json:"locked"`
}

// AuditEntry 是统一的操作留痕：撤回时点、改码理由、重算范围都写入这里。
type AuditEntry struct {
	Seq        int64     `json:"seq"`
	At         time.Time `json:"at"`
	Action     string    `json:"action"`
	ResponseID string    `json:"responseId,omitempty"`
	PersonID   string    `json:"personId,omitempty"`
	GroupID    string    `json:"groupId,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	// FromVersion/ToVersion 记录改码或模型升级涉及的编码表版本。
	FromVersion string `json:"fromVersion,omitempty"`
	ToVersion   string `json:"toVersion,omitempty"`
	// RecalcScope 是本次实际重算的分组；锁定组不会出现其中。
	RecalcScope []string `json:"recalcScope,omitempty"`
	// SkippedLocked 是因锁定而跳过重算的分组。
	SkippedLocked []string `json:"skippedLocked,omitempty"`
}

// WeightEntry 是样本权重表中的一行，与编码表同步插入、同步删除。
type WeightEntry struct {
	ResponseID string  `json:"responseId"`
	PersonID   string  `json:"personId"`
	GroupID    string  `json:"groupId"`
	Weight     float64 `json:"weight"`
}

// snapshot 是引擎完整状态的 JSON 持久化结构。
type snapshot struct {
	Responses    map[string]*Response   `json:"responses"`
	Weights      map[string]WeightEntry `json:"weights"`
	Groups       map[string]GroupState  `json:"groups"`
	FrozenStats  map[string]GroupStats  `json:"frozenStats,omitempty"`
	Withdrawals  []Withdrawal           `json:"withdrawals"`
	Blocked      map[string]Withdrawal  `json:"blocked"`
	ModelVersion string                 `json:"modelVersion"`
	AuditSeq     int64                  `json:"auditSeq"`
}
