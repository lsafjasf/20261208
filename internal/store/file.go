package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/lsafjasf/20261208/internal/model"
)

const (
	recordsFile     = "records.json"
	isolatedFile    = "isolated.json"
	submissionsFile = "submissions.json"
)

// FileStore is a durable JSON-file Store. Each mutation atomically rewrites
// the affected snapshot via temp file + rename, so a crashed process never
// leaves a half-written ledger. It supports cross-process duplicate
// submission replay because the submission ledger is read from disk.
type FileStore struct {
	dir string
	mu  sync.Mutex

	records     map[string]model.CommittedRecord
	recordOrder []string
	isolated    map[string]model.IsolatedRecord
	submissions map[string]model.SubmissionRecord
}

// NewFileStore opens (or initializes) a file-backed store at dir.
func NewFileStore(dir string) (*FileStore, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	fs := &FileStore{
		dir:         dir,
		records:     map[string]model.CommittedRecord{},
		isolated:    map[string]model.IsolatedRecord{},
		submissions: map[string]model.SubmissionRecord{},
	}
	if err := fs.load(); err != nil {
		return nil, err
	}
	return fs, nil
}

func (s *FileStore) load() error {
	if data, err := os.ReadFile(filepath.Join(s.dir, recordsFile)); err == nil {
		var snap struct {
			Records     map[string]model.CommittedRecord `json:"records"`
			RecordOrder []string                         `json:"record_order"`
		}
		if err := json.Unmarshal(data, &snap); err != nil {
			return err
		}
		s.records = snap.Records
		if s.records == nil {
			s.records = map[string]model.CommittedRecord{}
		}
		s.recordOrder = snap.RecordOrder
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if data, err := os.ReadFile(filepath.Join(s.dir, isolatedFile)); err == nil {
		if err := json.Unmarshal(data, &s.isolated); err != nil {
			return err
		}
		if s.isolated == nil {
			s.isolated = map[string]model.IsolatedRecord{}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if data, err := os.ReadFile(filepath.Join(s.dir, submissionsFile)); err == nil {
		if err := json.Unmarshal(data, &s.submissions); err != nil {
			return err
		}
		if s.submissions == nil {
			s.submissions = map[string]model.SubmissionRecord{}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// CommitRecord enforces the unique primary key and persists immediately.
func (s *FileStore) CommitRecord(_ context.Context, rec model.CommittedRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.records[rec.PrimaryKey]; exists {
		return ErrDuplicatePK
	}
	s.records[rec.PrimaryKey] = rec
	s.recordOrder = append(s.recordOrder, rec.PrimaryKey)
	return s.persistRecordsLocked()
}

// GetRecord returns the committed record for a primary key.
func (s *FileStore) GetRecord(primaryKey string) (model.CommittedRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[primaryKey]
	return rec, ok
}

// Records returns committed records in insertion order.
func (s *FileStore) Records() []model.CommittedRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.CommittedRecord, 0, len(s.recordOrder))
	for _, pk := range s.recordOrder {
		out = append(out, s.records[pk])
	}
	return out
}

// SaveIsolated upserts an isolated record by row key and persists.
func (s *FileStore) SaveIsolated(item model.IsolatedRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isolated[item.RowKey] = item
	return s.persistIsolatedLocked()
}

// Isolated returns all isolated records for a batch sorted by line number.
func (s *FileStore) Isolated(batchID string) []model.IsolatedRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []model.IsolatedRecord
	for _, item := range s.isolated {
		if item.BatchID == batchID {
			out = append(out, item)
		}
	}
	return sortIsolated(out)
}

// ResolveIsolated marks an isolated row resolved and persists the change.
func (s *FileStore) ResolveIsolated(rowKey, retryAttemptID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.isolated[rowKey]
	if !ok {
		return errors.New("store: isolated row not found: " + rowKey)
	}
	item.Status = model.StatusResolved
	item.ResolvedBy = retryAttemptID
	s.isolated[rowKey] = item
	return s.persistIsolatedLocked()
}

// GetSubmission returns a ledger entry.
func (s *FileStore) GetSubmission(submitKey string) (model.SubmissionRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, ok := s.submissions[submitKey]
	return sub, ok
}

// PutSubmission stores a ledger entry and persists.
func (s *FileStore) PutSubmission(sub model.SubmissionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.submissions[sub.SubmitKey] = sub
	return s.persistSubmissionsLocked()
}

func (s *FileStore) persistRecordsLocked() error {
	snap := struct {
		Records     map[string]model.CommittedRecord `json:"records"`
		RecordOrder []string                         `json:"record_order"`
	}{Records: s.records, RecordOrder: s.recordOrder}
	return atomicWriteJSON(filepath.Join(s.dir, recordsFile), snap)
}

func (s *FileStore) persistIsolatedLocked() error {
	return atomicWriteJSON(filepath.Join(s.dir, isolatedFile), s.isolated)
}

func (s *FileStore) persistSubmissionsLocked() error {
	return atomicWriteJSON(filepath.Join(s.dir, submissionsFile), s.submissions)
}

func sortIsolated(items []model.IsolatedRecord) []model.IsolatedRecord {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].AttemptID != items[j].AttemptID {
			return items[i].AttemptID < items[j].AttemptID
		}
		return items[i].LineNo < items[j].LineNo
	})
	return items
}

func atomicWriteJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
