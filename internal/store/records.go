package store

import (
	"fmt"
	"sync"

	"exportguard/internal/model"
)

const recordsFile = "export_records.json"

// RecordStore 持久化每次导出的判定依据。记录只追加，导出服务
// 不会查询历史记录来为新请求放行，因此无法用历史结果绕过检查。
type RecordStore struct {
	fs      *FileStore
	mu      sync.Mutex
	records []model.ExportRecord
}

// NewRecordStore 从数据目录加载导出记录文件。
func NewRecordStore(fs *FileStore) (*RecordStore, error) {
	s := &RecordStore{fs: fs}
	found, err := fs.readJSON(recordsFile, &s.records)
	if err != nil {
		return nil, fmt.Errorf("load export records: %w", err)
	}
	if !found {
		s.records = []model.ExportRecord{}
	}
	return s, nil
}

// Append 追加一条导出依据并落盘。
func (s *RecordStore) Append(record model.ExportRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records = append(s.records, record)
	return s.fs.writeJSON(recordsFile, s.records)
}

// List 返回导出依据副本，仅供审计查看。
func (s *RecordStore) List() []model.ExportRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.ExportRecord, len(s.records))
	copy(out, s.records)
	return out
}
