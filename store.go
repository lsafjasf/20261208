package groupdep

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// 台账文件名集中定义，避免命令与门禁各自拼写不一致。
const (
	fileMock          = "mock.json"
	fileWithdrawals   = "withdrawals.json"
	fileChecklist     = "checklist.json"
	fileDispositions  = "dispositions.json"
	fileTransfers     = "transfers.json"
	fileDestinations  = "permission-destinations.json"
	fileNotifications = "notifications.json"
	fileVerify        = "verify.json"
)

// Store 封装 -dir 下的 JSON 台账读写。进程内用互斥锁串行化同一进程的
// 读-改-写；每次落盘走临时文件 + rename，避免半成品 JSON 阻塞后续门禁。
type Store struct {
	dir string
	mu  sync.Mutex
}

func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) Path(name string) string { return filepath.Join(s.dir, name) }

// EnsureDir 确保台账目录存在（seed 时创建）。
func (s *Store) EnsureDir() error {
	return os.MkdirAll(s.dir, 0o755)
}

// LoadJSON 读取 JSON；文件不存在时返回 (false, nil)，由调用方决定零值策略。
func (s *Store) LoadJSON(name string, v any) (bool, error) {
	data, err := os.ReadFile(s.Path(name))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("读取 %s 失败: %w", name, err)
	}
	if len(bytesTrimSpace(data)) == 0 {
		return true, nil
	}
	if err := json.Unmarshal(data, v); err != nil {
		return false, fmt.Errorf("解析 %s 失败: %w", name, err)
	}
	return true, nil
}

// SaveJSON 以两格缩进 + 末尾换行写入，权限 0600（台账含权限去向与通知）。
func (s *Store) SaveJSON(name string, v any) error {
	if err := s.EnsureDir(); err != nil {
		return fmt.Errorf("创建台账目录失败: %w", err)
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 %s 失败: %w", name, err)
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(s.dir, "."+name+".tmp-*")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("写入 %s 失败: %w", name, err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("设置 %s 权限失败: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭 %s 失败: %w", name, err)
	}
	if err := os.Rename(tmpName, s.Path(name)); err != nil {
		return fmt.Errorf("落盘 %s 失败: %w", name, err)
	}
	return nil
}

func bytesTrimSpace(b []byte) []byte {
	start, end := 0, len(b)
	for start < end && (b[start] == ' ' || b[start] == '\n' || b[start] == '\r' || b[start] == '\t') {
		start++
	}
	for end > start && (b[end-1] == ' ' || b[end-1] == '\n' || b[end-1] == '\r' || b[end-1] == '\t') {
		end--
	}
	return b[start:end]
}

// LoadMock 读取本地 mock；缺失时给出可操作的错误提示。
func (s *Store) LoadMock() (*MockData, error) {
	var m MockData
	ok, err := s.LoadJSON(fileMock, &m)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("本地 mock 不存在：%s，请先运行 seed", s.Path(fileMock))
	}
	return &m, nil
}

func (s *Store) LoadChecklist() (*Checklist, error) {
	var c Checklist
	ok, err := s.LoadJSON(fileChecklist, &c)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("尚未生成逐项拆分清单：%s 不存在，请先运行 withdraw", s.Path(fileChecklist))
	}
	return &c, nil
}

func (s *Store) LoadDispositions() (*DispositionLedger, error) {
	var l DispositionLedger
	if _, err := s.LoadJSON(fileDispositions, &l); err != nil {
		return nil, err
	}
	if l.Items == nil {
		l.Items = []Disposition{}
	}
	return &l, nil
}

func (s *Store) LoadTransfers() (*TransferLedger, error) {
	var l TransferLedger
	if _, err := s.LoadJSON(fileTransfers, &l); err != nil {
		return nil, err
	}
	if l.Transfers == nil {
		l.Transfers = []Transfer{}
	}
	return &l, nil
}

func (s *Store) LoadDestinations() (*PermissionDestinationLedger, error) {
	var l PermissionDestinationLedger
	if _, err := s.LoadJSON(fileDestinations, &l); err != nil {
		return nil, err
	}
	if l.Destinations == nil {
		l.Destinations = []PermissionDestination{}
	}
	return &l, nil
}

func (s *Store) LoadNotifications() (*NotificationLedger, error) {
	var l NotificationLedger
	if _, err := s.LoadJSON(fileNotifications, &l); err != nil {
		return nil, err
	}
	if l.Notifications == nil {
		l.Notifications = []Notification{}
	}
	return &l, nil
}

// dispositionIndex 返回 itemID -> 处置 的映射（后写覆盖前写由调用方保证不冲突）。
func dispositionIndex(l *DispositionLedger) map[string]Disposition {
	idx := make(map[string]Disposition, len(l.Items))
	for _, d := range l.Items {
		idx[d.ItemID] = d
	}
	return idx
}
