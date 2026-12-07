package alttext

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

const (
	storeFile  = "alttext.json"
	ledgerFile = "edit-ledger.json"
	auditsDir  = "audits"
	dirPerm    = fs.FileMode(0o755)
	filePerm   = fs.FileMode(0o644)
)

// Store 把替代文本分组与编辑台账持久化在本地目录。
// 语言、坐标与可访问性状态在 alttext.json 中成组保存；
// 每次编辑追加写入 edit-ledger.json，记录语言与页面版本。
type Store struct {
	root string
	mu   sync.Mutex
}

// OpenStore 打开（必要时创建）存储目录。
func OpenStore(root string) (*Store, error) {
	if err := os.MkdirAll(root, dirPerm); err != nil {
		return nil, fmt.Errorf("alttext: create store: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(root, auditsDir), dirPerm); err != nil {
		return nil, fmt.Errorf("alttext: create audits dir: %w", err)
	}
	return &Store{root: root}, nil
}

func (s *Store) storePath() string  { return filepath.Join(s.root, storeFile) }
func (s *Store) ledgerPath() string { return filepath.Join(s.root, ledgerFile) }

// load 读取主数据文件，不存在时返回空分组。
func (s *Store) load(courseID string) (*StoreFile, error) {
	raw, err := os.ReadFile(s.storePath())
	if errors.Is(err, fs.ErrNotExist) {
		return &StoreFile{CourseID: courseID, Groups: []RegionGroup{}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("alttext: read store: %w", err)
	}
	var file StoreFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("alttext: parse store: %w", err)
	}
	if file.Groups == nil {
		file.Groups = []RegionGroup{}
	}
	return &file, nil
}

// snapshot 返回当前全部分组（按页面、区域、语言排序）。
func (s *Store) snapshot() ([]RegionGroup, error) {
	raw, err := os.ReadFile(s.storePath())
	if errors.Is(err, fs.ErrNotExist) {
		return []RegionGroup{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("alttext: read store: %w", err)
	}
	var file StoreFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("alttext: parse store: %w", err)
	}
	sortGroups(file.Groups)
	return file.Groups, nil
}

// List 返回当前全部分组。
func (s *Store) List() ([]RegionGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshot()
}

// Get 按页面、区域与语言读取单条分组。
func (s *Store) Get(key GroupKey) (*RegionGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	groups, err := s.snapshot()
	if err != nil {
		return nil, err
	}
	for i := range groups {
		g := &groups[i]
		if g.PageID == key.PageID && g.RegionID == key.RegionID && g.Language == key.Language {
			return g, nil
		}
	}
	return nil, ErrRecordNotFound
}

// Save 写入一条替代文本分组（同键覆盖），并追加编辑台账。
func (s *Store) Save(courseID string, group RegionGroup, entry LedgerEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	file, err := s.load(courseID)
	if err != nil {
		return err
	}
	replaced := false
	for i := range file.Groups {
		g := &file.Groups[i]
		if sameKey(*g, group) {
			file.Groups[i] = group
			replaced = true
			break
		}
	}
	if !replaced {
		file.Groups = append(file.Groups, group)
	}
	file.CourseID = courseID
	sortGroups(file.Groups)
	if err := s.writeJSON(s.storePath(), file); err != nil {
		return err
	}
	return s.appendLedger(entry)
}

// Ledger 返回追加式编辑台账，文件不存在时为空。
func (s *Store) Ledger() ([]LedgerEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readLedger()
}

// ReplaceAll 用审计后的分组整体替换主数据文件（不写台账），
// 让 JSON 中保存的可访问性状态与最新审计结果保持一致。
func (s *Store) ReplaceAll(courseID string, groups []RegionGroup) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sortGroups(groups)
	file := StoreFile{CourseID: courseID, Groups: groups}
	return s.writeJSON(s.storePath(), file)
}

func (s *Store) appendLedger(entry LedgerEntry) error {
	entries, err := s.readLedger()
	if err != nil {
		return err
	}
	entries = append(entries, entry)
	return s.writeJSON(s.ledgerPath(), entries)
}

// readLedger 是不加锁的内部读取，供已持锁的写路径复用。
func (s *Store) readLedger() ([]LedgerEntry, error) {
	raw, err := os.ReadFile(s.ledgerPath())
	if errors.Is(err, fs.ErrNotExist) {
		return []LedgerEntry{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("alttext: read ledger: %w", err)
	}
	var entries []LedgerEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("alttext: parse ledger: %w", err)
	}
	return entries, nil
}

// writeJSON 以缩进格式原子写入目标文件并 fsync 目录。
func (s *Store) writeJSON(path string, value any) error {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("alttext: encode json: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), filePerm); err != nil {
		return fmt.Errorf("alttext: write file: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("alttext: rename file: %w", err)
	}
	return syncDir(filepath.Dir(path))
}

// SaveReport 把审计报告存到 audits/ 目录，文件名带页面快照时间。
func (s *Store) SaveReport(report AuditReport) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := "audit-" + sanitize(report.At) + ".json"
	path := filepath.Join(s.root, auditsDir, name)
	if err := s.writeJSON(path, report); err != nil {
		return "", err
	}
	return path, nil
}

func sameKey(a, b RegionGroup) bool {
	return a.PageID == b.PageID && a.RegionID == b.RegionID && a.Language == b.Language
}

func sortGroups(groups []RegionGroup) {
	sort.Slice(groups, func(i, j int) bool {
		a, b := groups[i], groups[j]
		if a.PageID != b.PageID {
			return a.PageID < b.PageID
		}
		if a.RegionID != b.RegionID {
			return a.RegionID < b.RegionID
		}
		return a.Language < b.Language
	})
}

func syncDir(dir string) error {
	handle, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("alttext: open dir: %w", err)
	}
	defer handle.Close()
	if err := handle.Sync(); err != nil {
		return fmt.Errorf("alttext: fsync dir: %w", err)
	}
	return nil
}

func sanitize(value string) string {
	out := make([]rune, 0, len(value))
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			out = append(out, r)
		default:
			out = append(out, '-')
		}
	}
	return string(out)
}
