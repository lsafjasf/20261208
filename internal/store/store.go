// Package store persists committed records, isolated rows and the submission
// idempotency ledger. The primary-key index is the final backstop that a
// repeated submission or a duplicate key can never produce a second stored
// result.
package store

import (
	"context"
	"errors"
	"sync"

	"github.com/lsafjasf/20261208/internal/model"
)

// ErrDuplicatePK is returned when a committed primary key already exists.
var ErrDuplicatePK = errors.New("store: duplicate primary key")

// Store is the persistence boundary used by the pipeline.
type Store interface {
	CommitRecord(ctx context.Context, rec model.CommittedRecord) error
	GetRecord(primaryKey string) (model.CommittedRecord, bool)
	Records() []model.CommittedRecord
	SaveIsolated(item model.IsolatedRecord) error
	Isolated(batchID string) []model.IsolatedRecord
	ResolveIsolated(rowKey, retryAttemptID string) error
	GetSubmission(submitKey string) (model.SubmissionRecord, bool)
	PutSubmission(sub model.SubmissionRecord) error
}

// KeyLocker serializes work per submission key inside one process so racing
// duplicate submissions cannot both pass the ledger check.
type KeyLocker struct {
	mu sync.Map // map[string]*sync.Mutex
}

// Lock returns the mutex for key; call the returned unlock function.
func (l *KeyLocker) Lock(key string) func() {
	if l == nil {
		return func() {}
	}
	v, _ := l.mu.LoadOrStore(key, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// MemoryStore is an in-memory Store used by tests and the mock runner.
type MemoryStore struct {
	mu          sync.RWMutex
	records     map[string]model.CommittedRecord // primary key -> record
	recordOrder []string
	isolated    map[string]model.IsolatedRecord // row key -> item
	submissions map[string]model.SubmissionRecord
}

// NewMemoryStore creates an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		records:     map[string]model.CommittedRecord{},
		isolated:    map[string]model.IsolatedRecord{},
		submissions: map[string]model.SubmissionRecord{},
	}
}

// CommitRecord enforces the unique primary key.
func (s *MemoryStore) CommitRecord(_ context.Context, rec model.CommittedRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.records[rec.PrimaryKey]; exists {
		return ErrDuplicatePK
	}
	s.records[rec.PrimaryKey] = rec
	s.recordOrder = append(s.recordOrder, rec.PrimaryKey)
	return nil
}

// GetRecord returns the committed record for a primary key.
func (s *MemoryStore) GetRecord(primaryKey string) (model.CommittedRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.records[primaryKey]
	return rec, ok
}

// Records returns committed records in insertion order.
func (s *MemoryStore) Records() []model.CommittedRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.CommittedRecord, 0, len(s.recordOrder))
	for _, pk := range s.recordOrder {
		out = append(out, s.records[pk])
	}
	return out
}

// SaveIsolated upserts an isolated record by its attempt-scoped row key.
func (s *MemoryStore) SaveIsolated(item model.IsolatedRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isolated[item.RowKey] = item
	return nil
}

// Isolated returns all isolated records for a batch in row-key order.
func (s *MemoryStore) Isolated(batchID string) []model.IsolatedRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []model.IsolatedRecord
	for _, item := range s.isolated {
		if item.BatchID == batchID {
			out = append(out, item)
		}
	}
	return sortIsolated(out)
}

// ResolveIsolated marks an isolated row resolved while retaining its evidence.
func (s *MemoryStore) ResolveIsolated(rowKey, retryAttemptID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.isolated[rowKey]
	if !ok {
		return errors.New("store: isolated row not found: " + rowKey)
	}
	item.Status = model.StatusResolved
	item.ResolvedBy = retryAttemptID
	s.isolated[rowKey] = item
	return nil
}

// GetSubmission returns a ledger entry.
func (s *MemoryStore) GetSubmission(submitKey string) (model.SubmissionRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sub, ok := s.submissions[submitKey]
	return sub, ok
}

// PutSubmission stores a ledger entry by submit key.
func (s *MemoryStore) PutSubmission(sub model.SubmissionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.submissions[sub.SubmitKey] = sub
	return nil
}
