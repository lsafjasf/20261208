package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"loadforecast/internal/domain"
)

var (
	// ErrNotFound 表示请求的曲线或版本不存在。
	ErrNotFound = errors.New("store: record not found")
)

const (
	versionsFile     = "versions.json"
	lineageFile      = "lineage.json"
	approvalsFile    = "approvals.json"
	observationsFile = "observations.json"
	stateFile        = "state.json"
)

// diskState 持久化曲线状态与版本计数器。
type diskState struct {
	Curves      map[string]domain.CurveState `json:"curves"`
	NextVersion int64                        `json:"nextVersion"`
	IDCounter   int64                        `json:"idCounter"`
}

// Store 用 JSON 文件保存全部数据，内存中加锁串行化写操作。
type Store struct {
	dir string
	mu  sync.RWMutex

	versions     []domain.ForecastVersion
	lineage      []domain.LineageEntry
	approvals    []domain.ApprovalRecord
	observations []domain.Observation

	curves      map[string]domain.CurveState
	nextVersion int64
	idCounter   int64
}

// New 创建一个面向 dir 的存储，目录不存在时自动创建。
func New(dir string) *Store {
	return &Store{
		dir:    dir,
		curves: map[string]domain.CurveState{},
	}
}

// Load 从 JSON 文件恢复数据，文件缺失时按空库处理。
func (s *Store) Load(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("store: create dir: %w", err)
	}
	if err := readJSON(filepath.Join(s.dir, versionsFile), &s.versions); err != nil {
		return err
	}
	if err := readJSON(filepath.Join(s.dir, lineageFile), &s.lineage); err != nil {
		return err
	}
	if err := readJSON(filepath.Join(s.dir, approvalsFile), &s.approvals); err != nil {
		return err
	}
	if err := readJSON(filepath.Join(s.dir, observationsFile), &s.observations); err != nil {
		return err
	}
	var st diskState
	if err := readJSON(filepath.Join(s.dir, stateFile), &st); err != nil {
		return err
	}
	if st.Curves != nil {
		s.curves = st.Curves
	}
	s.nextVersion = st.NextVersion
	s.idCounter = st.IDCounter
	return nil
}

// saveAll 在持有写锁时把各聚合分别写入独立 JSON 文件。
func (s *Store) saveAll() error {
	if err := writeJSON(filepath.Join(s.dir, versionsFile), s.versions); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.dir, lineageFile), s.lineage); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.dir, approvalsFile), s.approvals); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.dir, observationsFile), s.observations); err != nil {
		return err
	}
	st := diskState{Curves: s.curves, NextVersion: s.nextVersion, IDCounter: s.idCounter}
	return writeJSON(filepath.Join(s.dir, stateFile), st)
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: read %s: %w", filepath.Base(path), err)
	}
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("store: parse %s: %w", filepath.Base(path), err)
	}
	return nil
}

// writeJSON 先写临时文件再 rename，保证进程中断不会留下半截 JSON。
func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("store: marshal %s: %w", filepath.Base(path), err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("store: write %s: %w", filepath.Base(path), err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("store: rename %s: %w", filepath.Base(path), err)
	}
	return nil
}
