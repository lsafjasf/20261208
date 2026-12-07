package track

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"sync"
	"time"
)

var (
	ErrOriginalRowRequired = errors.New("manual correction must carry the original row id")
	ErrChildNotFound       = errors.New("child record not found")
	ErrChildAlreadyExists  = errors.New("child record already exists")
	ErrUnknownField        = errors.New("unknown field")
	ErrNothingToRollBack   = errors.New("no changes in batch to roll back")
)

// ChildStore 可回滚的子记录存储，按原始记录引用索引。
type ChildStore struct {
	mu      sync.Mutex
	byRef   map[string]ChildRecord
	ordered []RecordRef
}

func NewChildStore(children []ChildRecord) *ChildStore {
	store := &ChildStore{byRef: make(map[string]ChildRecord, len(children))}
	for _, child := range children {
		store.byRef[child.Ref.Key()] = child
		store.ordered = append(store.ordered, child.Ref)
	}
	return store
}

func (s *ChildStore) List() []ChildRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ChildRecord, 0, len(s.ordered))
	for _, ref := range s.ordered {
		out = append(out, s.byRef[ref.Key()])
	}
	return out
}

// AuditService 记录每一次人工修正与整批回退，旧值永远留档。
type AuditService struct {
	mu      sync.Mutex
	store   *ChildStore
	changes []Change
	seq     int
}

func NewAuditService(store *ChildStore) *AuditService {
	return &AuditService{store: store}
}

// History 返回按时间顺序排列的完整审计轨迹。
func (a *AuditService) History() []Change {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]Change(nil), a.changes...)
}

// ChangesOf 返回指定批次的变更。
func (a *AuditService) ChangesOf(batchID string) []Change {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []Change
	for _, change := range a.changes {
		if change.BatchID == batchID {
			out = append(out, change)
		}
	}
	return out
}

// InsertChild 人工补录缺失子行，必须携带原行标识；旧值为空（该行原本不存在）。
func (a *AuditService) InsertChild(batchID string, child ChildRecord, reason string, at time.Time) (Change, error) {
	if child.Ref.RecordID == "" {
		return Change{}, ErrOriginalRowRequired
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.store.mu.Lock()
	defer a.store.mu.Unlock()

	if _, exists := a.store.byRef[child.Ref.Key()]; exists {
		return Change{}, fmt.Errorf("%w: %s", ErrChildAlreadyExists, child.Ref.Key())
	}
	a.store.byRef[child.Ref.Key()] = child
	a.store.ordered = append(a.store.ordered, child.Ref)

	change := a.recordLocked(batchID, "insert-child", child.Ref, "row",
		nil, ptr(strconv.FormatInt(child.Qty, 10)), reason, at)
	return change, nil
}

// UpdateQty 人工修正子行数量，旧值留档，必须携带原行标识。
func (a *AuditService) UpdateQty(batchID string, ref RecordRef, newQty int64, reason string, at time.Time) (Change, error) {
	if ref.RecordID == "" {
		return Change{}, ErrOriginalRowRequired
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.store.mu.Lock()
	defer a.store.mu.Unlock()

	child, ok := a.store.byRef[ref.Key()]
	if !ok {
		return Change{}, fmt.Errorf("%w: %s", ErrChildNotFound, ref.Key())
	}
	oldQty := child.Qty
	child.Qty = newQty
	a.store.byRef[ref.Key()] = child

	change := a.recordLocked(batchID, "update-qty", ref, childSourceField,
		ptr(strconv.FormatInt(oldQty, 10)), ptr(strconv.FormatInt(newQty, 10)), reason, at)
	return change, nil
}

// RollbackBatch 整批回退：按逆序恢复每个变更的旧值，回退动作本身也留旧值。
func (a *AuditService) RollbackBatch(originalBatchID, rollbackBatchID string, reason string, at time.Time) ([]Change, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	var targets []Change
	for _, change := range a.changes {
		if change.BatchID == originalBatchID {
			targets = append(targets, change)
		}
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrNothingToRollBack, originalBatchID)
	}

	sort.SliceStable(targets, func(i, j int) bool {
		return targets[i].ChangeID > targets[j].ChangeID
	})

	a.store.mu.Lock()
	defer a.store.mu.Unlock()

	rollbacks := make([]Change, 0, len(targets))
	for _, target := range targets {
		switch target.Kind {
		case "insert-child":
			delete(a.store.byRef, target.Target.Key())
			a.removeOrderedLocked(target.Target)
		case "update-qty":
			child, ok := a.store.byRef[target.Target.Key()]
			if !ok {
				return nil, fmt.Errorf("%w during rollback: %s", ErrChildNotFound, target.Target.Key())
			}
			if target.Field != childSourceField {
				return nil, fmt.Errorf("%w: %s", ErrUnknownField, target.Field)
			}
			oldQty, err := strconv.ParseInt(deref(target.OldValue), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("corrupt old value for %s: %w", target.Target.Key(), err)
			}
			child.Qty = oldQty
			a.store.byRef[target.Target.Key()] = child
		default:
			return nil, fmt.Errorf("%w: %s", ErrUnknownField, target.Kind)
		}

		rollback := a.recordLocked(rollbackBatchID, "rollback-"+target.Kind, target.Target,
			target.Field, target.NewValue, target.OldValue, reason, at)
		rollback.Reverses = target.ChangeID
		a.changes[len(a.changes)-1] = rollback
		rollbacks = append(rollbacks, rollback)
	}
	return rollbacks, nil
}

func (a *AuditService) removeOrderedLocked(ref RecordRef) {
	key := ref.Key()
	kept := a.store.ordered[:0]
	for _, existing := range a.store.ordered {
		if existing.Key() != key {
			kept = append(kept, existing)
		}
	}
	a.store.ordered = kept
}

func (a *AuditService) recordLocked(batchID, kind string, ref RecordRef, field string,
	oldValue, newValue *string, reason string, at time.Time) Change {
	a.seq++
	change := Change{
		ChangeID:      fmt.Sprintf("CHG-%s-%04d", batchID, a.seq),
		BatchID:       batchID,
		Kind:          kind,
		Target:        ref,
		OriginalRowID: ref.Key(),
		Field:         field,
		OldValue:      oldValue,
		NewValue:      newValue,
		Reason:        reason,
		At:            at.UTC(),
	}
	a.changes = append(a.changes, change)
	return change
}

func ptr(v string) *string { return &v }

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
