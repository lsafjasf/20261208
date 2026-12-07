package handover

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// 持久化文件名：权限回收顺序与唯一生效记录均为 JSON 文件。
const (
	orgFile         = "org.json"
	handoffsFile    = "handoffs.json"
	effectiveFile   = "effective-handoff.json"
	revocationsFile = "permission-revocations.json"
	conflictsFile   = "conflicts.json"
	eventsFile      = "events.jsonl"
)

// HandoffFile 是 handoffs.json 的根结构。
type HandoffFile struct {
	Handoffs []*Handoff `json:"handoffs"`
}

// Store 封装一个存储目录：进程内互斥 + 跨进程 flock + JSON 原子写。
type Store struct {
	dir string
	mu  sync.Mutex
}

// NewStore 创建存储目录并返回 Store。
func NewStore(dir string) (*Store, error) {
	if dir == "" {
		return nil, ErrInvalidRequest
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

// Dir 返回存储目录。
func (s *Store) Dir() string { return s.dir }

// Lock 加进程内互斥；跨进程锁由 withTransaction 另行获取。
func (s *Store) Lock()   { s.mu.Lock() }
func (s *Store) Unlock() { s.mu.Unlock() }

// withTransaction 在持有进程内锁与跨进程 flock 的情况下执行 fn，
// fn 内读取的状态与后续写入对所有并发进程串行可见。
func (s *Store) withTransaction(fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	lk, err := acquireProcessLock(s.dir)
	if err != nil {
		return err
	}
	defer lk.release()
	return fn()
}

func (s *Store) path(name string) string { return filepath.Join(s.dir, name) }

// readJSON 读取 JSON 文件；文件不存在时返回零值与 nil。
func readJSON[T any](path string) (*T, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return new(T), nil
	}
	if err != nil {
		return nil, err
	}
	var v T
	if len(raw) == 0 {
		return &v, nil
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", filepath.Base(path), err)
	}
	return &v, nil
}

// writeJSONAtomic 先写同目录临时文件并 fsync，再原子 rename，最后 fsync 目录。
func writeJSONAtomic(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	fsyncDir(dir)
	return nil
}

func fsyncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}

// LoadOrg 读取组织名册；不存在时用本地 mock 种子初始化并落盘。
func (s *Store) LoadOrg() (*Org, error) {
	org, err := readJSON[Org](s.path(orgFile))
	if err != nil {
		return nil, err
	}
	if len(org.Users) == 0 || len(org.Courses) == 0 {
		org = MockOrg()
		if err := s.SaveOrg(org); err != nil {
			return nil, err
		}
	}
	return org, nil
}

// SaveOrg 原子写入组织名册。
func (s *Store) SaveOrg(org *Org) error {
	return writeJSONAtomic(s.path(orgFile), org)
}

// LoadHandoffs 读取全部交接单。
func (s *Store) LoadHandoffs() (*HandoffFile, error) {
	return readJSON[HandoffFile](s.path(handoffsFile))
}

// SaveHandoffs 原子写入全部交接单。
func (s *Store) SaveHandoffs(hf *HandoffFile) error {
	return writeJSONAtomic(s.path(handoffsFile), hf)
}

// LoadEffective 读取唯一生效记录文件。
func (s *Store) LoadEffective() (*EffectiveFile, error) {
	ef, err := readJSON[EffectiveFile](s.path(effectiveFile))
	if err != nil {
		return nil, err
	}
	if ef.Records == nil {
		ef.Records = map[string]EffectiveRecord{}
	}
	return ef, nil
}

// SaveEffective 原子写入唯一生效记录。
func (s *Store) SaveEffective(ef *EffectiveFile) error {
	return writeJSONAtomic(s.path(effectiveFile), ef)
}

// LoadRevocations 读取权限回收顺序与执行记录。
func (s *Store) LoadRevocations() (*RevocationFile, error) {
	rf, err := readJSON[RevocationFile](s.path(revocationsFile))
	if err != nil {
		return nil, err
	}
	if len(rf.Order) == 0 {
		rf.Order = append([]Permission(nil), RevocationOrder...)
	}
	return rf, nil
}

// SaveRevocations 原子写入权限回收文件。
func (s *Store) SaveRevocations(rf *RevocationFile) error {
	if len(rf.Order) == 0 {
		rf.Order = append([]Permission(nil), RevocationOrder...)
	}
	return writeJSONAtomic(s.path(revocationsFile), rf)
}

// LoadConflicts 读取冲突记录。
func (s *Store) LoadConflicts() ([]ConflictRecord, error) {
	cf, err := readJSON[[]ConflictRecord](s.path(conflictsFile))
	if err != nil {
		return nil, err
	}
	if cf == nil {
		return []ConflictRecord{}, nil
	}
	return *cf, nil
}

// SaveConflicts 原子写入冲突记录。
func (s *Store) SaveConflicts(records []ConflictRecord) error {
	return writeJSONAtomic(s.path(conflictsFile), records)
}

// AppendEvent 向 events.jsonl 追加一条事件（带单调序号）。
func (s *Store) AppendEvent(ev Event) error {
	ev.Seq = s.nextEventSeq()
	if ev.Time.IsZero() {
		ev.Time = time.Now().UTC()
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.path(eventsFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(raw, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// ReadEvents 读取全部台账事件。
func (s *Store) ReadEvents() ([]Event, error) {
	f, err := os.Open(s.path(eventsFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var events []Event
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var ev Event
		if err := json.Unmarshal(line, &ev); err != nil {
			return nil, err
		}
		events = append(events, ev)
	}
	return events, scanner.Err()
}

func (s *Store) nextEventSeq() int {
	events, err := s.ReadEvents()
	if err != nil || len(events) == 0 {
		return 1
	}
	return events[len(events)-1].Seq + 1
}

// RemoveAll 清空存储目录内的持久化文件（demo 重置用），保留目录与锁。
func (s *Store) RemoveAll() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() == lockFileName {
			continue
		}
		if err := os.RemoveAll(filepath.Join(s.dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
