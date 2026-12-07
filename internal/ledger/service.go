// Package ledger 实现会议议题版本、结论锁定、撤回传播与重开规则。
package ledger

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"decisionledger/internal/domain"
	"decisionledger/internal/store"
)

var (
	ErrNotFound          = errors.New("记录不存在")
	ErrInvalidTransition = errors.New("状态转换不合法")
	ErrMissingBasis      = errors.New("重开必须说明理由与依据")
	ErrMissingEvidence   = errors.New("必须提供有效参与人证据")
)

// Ledger 持有已加载记录；所有变更先发生在内存，再由 Save 原子落盘。
type Ledger struct {
	store *store.Store
	state *store.State
	now   func() time.Time
}

// Open 从分文件数据目录加载台账。
func Open(st *store.Store) (*Ledger, error) {
	state, err := st.Load()
	if err != nil {
		return nil, err
	}
	return &Ledger{store: st, state: state, now: time.Now}, nil
}

// New 使用给定状态构造台账，主要供测试与本地演示使用。
func New(st *store.Store, state *store.State) *Ledger {
	if state == nil {
		state = &store.State{}
	}
	return &Ledger{store: st, state: state, now: time.Now}
}

// SetClock 注入确定性时钟，返回旧时钟便于测试恢复。
func (l *Ledger) SetClock(now func() time.Time) func() time.Time {
	old := l.now
	l.now = now
	return old
}

func (l *Ledger) State() *store.State { return l.state }

func (l *Ledger) Save() error { return l.store.Save(l.state) }

func (l *Ledger) SaveReport(report any) error { return l.store.SaveReport(report) }

func (l *Ledger) StoreReportPath() string { return l.store.ReportPath() }

func (l *Ledger) topic(topicID string) (*domain.Topic, error) {
	for index := range l.state.Topics {
		if l.state.Topics[index].ID == topicID {
			return &l.state.Topics[index], nil
		}
	}
	return nil, fmt.Errorf("%w: 议题 %s", ErrNotFound, topicID)
}

func (l *Ledger) topicVersion(topicID, versionID string) (*domain.TopicVersion, error) {
	topic, err := l.topic(topicID)
	if err != nil {
		return nil, err
	}
	for index := range topic.Versions {
		if topic.Versions[index].ID == versionID {
			return &topic.Versions[index], nil
		}
	}
	return nil, fmt.Errorf("%w: 议题版本 %s", ErrNotFound, versionID)
}

func (l *Ledger) proposal(proposalID string) (*domain.Proposal, error) {
	for index := range l.state.Proposals {
		if l.state.Proposals[index].ID == proposalID {
			return &l.state.Proposals[index], nil
		}
	}
	return nil, fmt.Errorf("%w: 提案 %s", ErrNotFound, proposalID)
}

func (l *Ledger) task(taskID string) (*domain.Task, error) {
	for index := range l.state.Tasks {
		if l.state.Tasks[index].ID == taskID {
			return &l.state.Tasks[index], nil
		}
	}
	return nil, fmt.Errorf("%w: 任务 %s", ErrNotFound, taskID)
}

func nonEmpty(values ...string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return false
		}
	}
	return true
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func appendUnique(values []string, target string) []string {
	if contains(values, target) {
		return values
	}
	return append(values, target)
}
