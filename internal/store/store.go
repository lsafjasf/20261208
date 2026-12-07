// Package store 以独立 JSON 文件保存各类会议决策记录。
package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"decisionledger/internal/domain"
)

const (
	TopicsName        = "topics.json"
	MeetingsName      = "meetings.json"
	DisputesName      = "disputes.json"
	ProposalsName     = "proposals.json"
	TasksName         = "tasks.json"
	ActionChangesName = "action-changes.json"
	ReportName        = "report.json"
)

// State 是跨文件加载后的完整内存视图。每类记录仍分别落盘。
type State struct {
	Topics        []domain.Topic
	Meetings      []domain.MeetingVersion
	Disputes      []domain.Dispute
	Proposals     []domain.Proposal
	Tasks         []domain.Task
	ActionChanges []domain.ActionChange
}

type topicsFile struct {
	Schema string         `json:"schema"`
	Topics []domain.Topic `json:"topics"`
}

type meetingsFile struct {
	Schema   string                  `json:"schema"`
	Meetings []domain.MeetingVersion `json:"meetings"`
}

type disputesFile struct {
	Schema   string           `json:"schema"`
	Disputes []domain.Dispute `json:"disputes"`
}

type proposalsFile struct {
	Schema    string            `json:"schema"`
	Proposals []domain.Proposal `json:"proposals"`
}

type tasksFile struct {
	Schema string        `json:"schema"`
	Tasks  []domain.Task `json:"tasks"`
}

type actionsFile struct {
	Schema  string                `json:"schema"`
	Changes []domain.ActionChange `json:"changes"`
}

// Store 绑定一个本地数据目录。
type Store struct {
	root string
}

func New(root string) *Store { return &Store{root: root} }

func (s *Store) Root() string { return s.root }

func (s *Store) TopicsPath() string        { return filepath.Join(s.root, TopicsName) }
func (s *Store) MeetingsPath() string      { return filepath.Join(s.root, MeetingsName) }
func (s *Store) DisputesPath() string      { return filepath.Join(s.root, DisputesName) }
func (s *Store) ProposalsPath() string     { return filepath.Join(s.root, ProposalsName) }
func (s *Store) TasksPath() string         { return filepath.Join(s.root, TasksName) }
func (s *Store) ActionChangesPath() string { return filepath.Join(s.root, ActionChangesName) }
func (s *Store) ReportPath() string        { return filepath.Join(s.root, ReportName) }

// Load 读取所有分文件；尚未初始化的数据目录返回空状态。
func (s *Store) Load() (*State, error) {
	state := &State{}
	if err := loadOptional(s.TopicsPath(), &topicsFile{}, func(v any) {
		state.Topics = v.(*topicsFile).Topics
	}); err != nil {
		return nil, err
	}
	if err := loadOptional(s.MeetingsPath(), &meetingsFile{}, func(v any) {
		state.Meetings = v.(*meetingsFile).Meetings
	}); err != nil {
		return nil, err
	}
	if err := loadOptional(s.DisputesPath(), &disputesFile{}, func(v any) {
		state.Disputes = v.(*disputesFile).Disputes
	}); err != nil {
		return nil, err
	}
	if err := loadOptional(s.ProposalsPath(), &proposalsFile{}, func(v any) {
		state.Proposals = v.(*proposalsFile).Proposals
	}); err != nil {
		return nil, err
	}
	if err := loadOptional(s.TasksPath(), &tasksFile{}, func(v any) {
		state.Tasks = v.(*tasksFile).Tasks
	}); err != nil {
		return nil, err
	}
	if err := loadOptional(s.ActionChangesPath(), &actionsFile{}, func(v any) {
		state.ActionChanges = v.(*actionsFile).Changes
	}); err != nil {
		return nil, err
	}
	return state, nil
}

// Save 将六类记录分别写回独立文件。
func (s *Store) Save(state *State) error {
	if err := WriteJSONAtomic(s.TopicsPath(), topicsFile{Schema: domain.Schema, Topics: state.Topics}); err != nil {
		return err
	}
	if err := WriteJSONAtomic(s.MeetingsPath(), meetingsFile{Schema: domain.Schema, Meetings: state.Meetings}); err != nil {
		return err
	}
	if err := WriteJSONAtomic(s.DisputesPath(), disputesFile{Schema: domain.Schema, Disputes: state.Disputes}); err != nil {
		return err
	}
	if err := WriteJSONAtomic(s.ProposalsPath(), proposalsFile{Schema: domain.Schema, Proposals: state.Proposals}); err != nil {
		return err
	}
	if err := WriteJSONAtomic(s.TasksPath(), tasksFile{Schema: domain.Schema, Tasks: state.Tasks}); err != nil {
		return err
	}
	return WriteJSONAtomic(s.ActionChangesPath(), actionsFile{Schema: domain.Schema, Changes: state.ActionChanges})
}

func (s *Store) SaveReport(report any) error {
	return WriteJSONAtomic(s.ReportPath(), report)
}

func loadOptional(path string, target any, assign func(any)) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return err
	}
	assign(target)
	return nil
}

// WriteJSONAtomic 通过同目录临时文件 + rename 原子写入。
func WriteJSONAtomic(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
