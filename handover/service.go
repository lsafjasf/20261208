package handover

import (
	"errors"
	"os"
	"time"
)

// Service 是交接领域的应用服务，所有写操作都经 Store 的
// 进程内互斥与跨进程 flock 串行化。
type Service struct {
	store *Store
	now   func() time.Time
	pid   int
}

// NewService 打开（必要时创建）存储目录，并在缺少 org.json 时注入本地 mock 名册。
func NewService(dir string) (*Service, error) {
	store, err := NewStore(dir)
	if err != nil {
		return nil, err
	}
	if _, err := store.LoadOrg(); err != nil {
		return nil, err
	}
	return &Service{store: store, now: time.Now, pid: os.Getpid()}, nil
}

// Store 暴露底层存储（CLI/测试使用）。
func (s *Service) Store() *Store { return s.store }

// SetClock 注入时钟（测试用）。
func (s *Service) SetClock(now func() time.Time) {
	if now != nil {
		s.now = now
	}
}

func (s *Service) clock() time.Time { return s.now().UTC() }

// ApplyResult 是一次交接申请的结果。
type ApplyResult struct {
	Handoff  *Handoff
	Replayed bool // true 表示命中幂等键，返回既有交接单
}

// ActionResult 是确认/审批等单项动作的结果。
type ActionResult struct {
	Handoff  *Handoff
	Item     *HandoffItem
	Replayed bool
}

// Apply 创建交接单：校验操作范围 -> 幂等查找 -> 冲突裁决 -> 按职责拆分 ->
// 落 handoffs.json 与唯一 effective-handoff.json -> 追加事件台账。
// 同一幂等键重复调用返回同一交接单，不产生重复事项或重复生效记录。
func (s *Service) Apply(req HandoffRequest) (*ApplyResult, error) {
	key := req.Key
	if key == "" {
		key = deriveKey(req)
	}
	now := s.clock()
	var out *ApplyResult
	err := s.store.withTransaction(func() error {
		org, err := s.store.LoadOrg()
		if err != nil {
			return err
		}
		course, ok := org.CourseByID(req.CourseID)
		if !ok {
			return &ScopeError{Op: string(OpApplyHandoff), Actor: req.FromID, Reason: "课程不存在: " + req.CourseID}
		}
		from, _ := org.UserByID(req.FromID)
		to, _ := org.UserByID(req.ToID)
		if err := Authorize(OpApplyHandoff, from, AuthContext{Course: course, Recipient: to}); err != nil {
			return err
		}
		if req.FromID == "" || req.ToID == "" {
			return ErrInvalidRequest
		}

		hf, err := s.store.LoadHandoffs()
		if err != nil {
			return err
		}
		for _, h := range hf.Handoffs {
			if h.IdempotencyKey == key {
				out = &ApplyResult{Handoff: h, Replayed: true}
				return nil
			}
		}

		ef, err := s.store.LoadEffective()
		if err != nil {
			return err
		}
		if rec, exists := ef.Records[req.CourseID]; exists && rec.Status == EffectiveActive &&
			rec.IdempotencyKey != key {
			return s.rejectConflict(req, key, rec, now)
		}

		plan, err := SplitTasks(req, org)
		if err != nil {
			return err
		}
		fromUser, _ := org.UserByID(req.FromID)
		toUser, _ := org.UserByID(req.ToID)
		h := &Handoff{
			ID:             handoffIDFromKey(key),
			IdempotencyKey: key,
			Source:         req.Source,
			CourseID:       course.ID,
			CourseTitle:    course.Title,
			FromOwnerID:    fromUser.ID,
			FromOwnerName:  fromUser.Name,
			ToOwnerID:      toUser.ID,
			ToOwnerName:    toUser.Name,
			Lanes:          plan.Lanes,
			Items:          plan.Items,
			Status:         HandoffActive,
			CreatedAt:      now,
			UpdatedAt:      now,
			AppliedPID:     s.pid,
		}
		hf.Handoffs = append(hf.Handoffs, h)
		if err := s.store.SaveHandoffs(hf); err != nil {
			return err
		}
		ef.Records[course.ID] = EffectiveRecord{
			CourseID:       course.ID,
			HandoffID:      h.ID,
			IdempotencyKey: key,
			FromOwnerID:    h.FromOwnerID,
			ToOwnerID:      h.ToOwnerID,
			Status:         EffectiveActive,
			Token:          tokenFor(h.ID, key, now),
			AppliedAt:      now,
			AppliedPID:     s.pid,
		}
		if err := s.store.SaveEffective(ef); err != nil {
			return err
		}
		if err := s.store.AppendEvent(Event{
			Time: now, Type: "handoff.applied", Handoff: h.ID, Actor: h.FromOwnerID,
			Detail: map[string]any{
				"key": key, "source": req.Source, "to": h.ToOwnerID,
				"lanes": len(h.Lanes), "items": len(h.Items), "pid": s.pid,
			},
		}); err != nil {
			return err
		}
		out = &ApplyResult{Handoff: h, Replayed: false}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// rejectConflict 落冲突记录与台账，并返回 ConflictError。
func (s *Service) rejectConflict(req HandoffRequest, key string, winner EffectiveRecord, now time.Time) error {
	cf, err := s.store.LoadConflicts()
	if err != nil {
		return err
	}
	rec := ConflictRecord{
		ID:             conflictID(key, now),
		CourseID:       req.CourseID,
		WinnerHandoff:  winner.HandoffID,
		WinnerKey:      winner.IdempotencyKey,
		LoserKey:       key,
		LoserSource:    req.Source,
		ExistingToUser: winner.ToOwnerID,
		IncomingToUser: req.ToID,
		Source:         req.Source,
		PID:            s.pid,
		At:             now,
	}
	cf = append(cf, rec)
	if err := s.store.SaveConflicts(cf); err != nil {
		return err
	}
	if err := s.store.AppendEvent(Event{
		Time: now, Type: "handoff.conflict_rejected", Handoff: winner.HandoffID,
		Actor: req.FromID,
		Detail: map[string]any{
			"loser_key": key, "loser_source": req.Source,
			"incoming_to": req.ToID, "pid": s.pid, "conflict_id": rec.ID,
		},
	}); err != nil {
		return err
	}
	return &ConflictError{
		CourseID: req.CourseID, WinnerHandoff: winner.HandoffID,
		WinnerKey: winner.IdempotencyKey, LoserKey: key, Record: rec,
	}
}

// ConfirmItem 由事项的职责责任人确认素材/勘误事项。
func (s *Service) ConfirmItem(handoffID, itemID, actorID string) (*ActionResult, error) {
	now := s.clock()
	var result *ActionResult
	err := s.store.withTransaction(func() error {
		org, err := s.store.LoadOrg()
		if err != nil {
			return err
		}
		actor, ok := org.UserByID(actorID)
		if !ok {
			return &ScopeError{Op: string(OpConfirmItem), Actor: actorID, Reason: "操作人不存在"}
		}
		h, item, err := s.loadHandoffItem(handoffID, itemID)
		if err != nil {
			return err
		}
		if err := Authorize(OpConfirmItem, actor, AuthContext{Handoff: h, Item: item}); err != nil {
			return err
		}
		if item.Status == ItemConfirmed && item.ConfirmBy == actorID {
			result = &ActionResult{Handoff: h, Item: item, Replayed: true}
			return nil
		}
		if item.Status != ItemPending {
			return &ScopeError{Op: string(OpConfirmItem), Actor: actorID,
				Reason: "事项当前状态为 " + string(item.Status) + "，不能确认"}
		}
		if !CanTransitionItem(item.Status, ItemConfirmed) {
			return ErrItemNotPending
		}
		ts := now
		item.Status = ItemConfirmed
		item.ConfirmBy = actorID
		item.ConfirmAt = &ts
		h.UpdatedAt = now
		if err := s.persistHandoff(h); err != nil {
			return err
		}
		if err := s.store.AppendEvent(Event{
			Time: now, Type: "item.confirmed", Handoff: h.ID, Actor: actorID,
			Detail: map[string]any{"item": item.ID, "category": string(item.Category), "lane": item.LaneName},
		}); err != nil {
			return err
		}
		result = &ActionResult{Handoff: h, Item: item, Replayed: false}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ApproveItem 由审批责任人签发审批回执；回执哈希永久可验。
func (s *Service) ApproveItem(handoffID, itemID, actorID, comment string) (*ActionResult, error) {
	now := s.clock()
	var result *ActionResult
	err := s.store.withTransaction(func() error {
		org, err := s.store.LoadOrg()
		if err != nil {
			return err
		}
		actor, ok := org.UserByID(actorID)
		if !ok {
			return &ScopeError{Op: string(OpApproveItem), Actor: actorID, Reason: "操作人不存在"}
		}
		h, item, err := s.loadHandoffItem(handoffID, itemID)
		if err != nil {
			return err
		}
		if err := Authorize(OpApproveItem, actor, AuthContext{Handoff: h, Item: item}); err != nil {
			return err
		}
		if item.Status == ItemApproved && item.Receipt != nil {
			result = &ActionResult{Handoff: h, Item: item, Replayed: true}
			return nil
		}
		if item.Status != ItemPending {
			return &ScopeError{Op: string(OpApproveItem), Actor: actorID,
				Reason: "审批事项当前状态为 " + string(item.Status) + "，不能签发"}
		}
		receipt := NewReceipt(receiptID(h.ID, item.ID), h.ID, item.ID, actorID, comment, now)
		item.Status = ItemApproved
		item.Receipt = receipt
		h.UpdatedAt = now
		if err := s.persistHandoff(h); err != nil {
			return err
		}
		if err := s.store.AppendEvent(Event{
			Time: now, Type: "approval.receipted", Handoff: h.ID, Actor: actorID,
			Detail: map[string]any{"item": item.ID, "receipt": receipt.ID, "hash": receipt.Hash},
		}); err != nil {
			return err
		}
		result = &ActionResult{Handoff: h, Item: item, Replayed: false}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// CompleteHandoff 闭环交接：存在未确认事项时返回 PendingError 继续阻塞；
// 全部确认/审批后交接完成，并把课程负责人正式转移给接收人。
func (s *Service) CompleteHandoff(handoffID, actorID string) (*Handoff, error) {
	now := s.clock()
	var done *Handoff
	err := s.store.withTransaction(func() error {
		org, err := s.store.LoadOrg()
		if err != nil {
			return err
		}
		actor, ok := org.UserByID(actorID)
		if !ok {
			return &ScopeError{Op: string(OpComplete), Actor: actorID, Reason: "操作人不存在"}
		}
		h, err := s.loadHandoff(handoffID)
		if err != nil {
			return err
		}
		if err := Authorize(OpComplete, actor, AuthContext{Handoff: h}); err != nil {
			return err
		}
		if h.Status == HandoffCompleted {
			done = h
			return nil
		}
		if h.Status != HandoffActive {
			return &ScopeError{Op: string(OpComplete), Actor: actorID,
				Reason: "交接单状态为 " + string(h.Status) + "，不能闭环"}
		}
		if pending := h.PendingItems(); len(pending) > 0 {
			ids := make([]string, 0, len(pending))
			for _, it := range pending {
				ids = append(ids, it.ID)
			}
			return &PendingError{HandoffID: h.ID, ItemIDs: ids}
		}
		ts := now
		h.Status = HandoffCompleted
		h.CompletedAt = &ts
		h.UpdatedAt = now
		if course, ok := org.CourseByID(h.CourseID); ok {
			course.OwnerID = h.ToOwnerID
			if err := s.store.SaveOrg(org); err != nil {
				return err
			}
		}
		if err := s.persistHandoff(h); err != nil {
			return err
		}
		ef, err := s.store.LoadEffective()
		if err != nil {
			return err
		}
		if rec, ok := ef.Records[h.CourseID]; ok && rec.HandoffID == h.ID {
			rec.Status = EffectiveCompleted
			ef.Records[h.CourseID] = rec
			if err := s.store.SaveEffective(ef); err != nil {
				return err
			}
		}
		if err := s.store.AppendEvent(Event{
			Time: now, Type: "handoff.completed", Handoff: h.ID, Actor: actorID,
			Detail: map[string]any{"new_owner": h.ToOwnerID},
		}); err != nil {
			return err
		}
		done = h
		return nil
	})
	if err != nil {
		return nil, err
	}
	return done, nil
}

// loadHandoff 在事务内读取并返回交接单指针（指向 HandoffFile 内元素）。
func (s *Service) loadHandoff(id string) (*Handoff, error) {
	hf, err := s.store.LoadHandoffs()
	if err != nil {
		return nil, err
	}
	for _, h := range hf.Handoffs {
		if h.ID == id {
			return h, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Service) loadHandoffItem(handoffID, itemID string) (*Handoff, *HandoffItem, error) {
	h, err := s.loadHandoff(handoffID)
	if err != nil {
		return nil, nil, err
	}
	item := h.ItemByID(itemID)
	if item == nil {
		return nil, nil, ErrNotFound
	}
	return h, item, nil
}

// persistHandoff 重新加载 handoffs.json 并写回，避免覆盖并发（锁内其实无并发，
// 但保持“整文件写回”的统一路径）。
func (s *Service) persistHandoff(h *Handoff) error {
	hf, err := s.store.LoadHandoffs()
	if err != nil {
		return err
	}
	for i, existing := range hf.Handoffs {
		if existing.ID == h.ID {
			hf.Handoffs[i] = h
			return s.store.SaveHandoffs(hf)
		}
	}
	hf.Handoffs = append(hf.Handoffs, h)
	return s.store.SaveHandoffs(hf)
}

// GetHandoff 读取交接单。
func (s *Service) GetHandoff(id string) (*Handoff, error) { return s.loadHandoff(id) }

// ListHandoffs 列出全部交接单。
func (s *Service) ListHandoffs() ([]*Handoff, error) {
	hf, err := s.store.LoadHandoffs()
	if err != nil {
		return nil, err
	}
	return hf.Handoffs, nil
}

// EffectiveRecordFor 读取某课程的唯一生效记录。
func (s *Service) EffectiveRecordFor(courseID string) (*EffectiveRecord, error) {
	ef, err := s.store.LoadEffective()
	if err != nil {
		return nil, err
	}
	rec, ok := ef.Records[courseID]
	if !ok {
		return nil, ErrNotFound
	}
	return &rec, nil
}

// EffectiveFile 读取唯一生效文件。
func (s *Service) EffectiveFile() (*EffectiveFile, error) { return s.store.LoadEffective() }

// RevocationFile 读取权限回收顺序与记录。
func (s *Service) RevocationFile() (*RevocationFile, error) { return s.store.LoadRevocations() }

// Conflicts 读取冲突记录。
func (s *Service) Conflicts() ([]ConflictRecord, error) { return s.store.LoadConflicts() }

// Org 读取组织名册。
func (s *Service) Org() (*Org, error) { return s.store.LoadOrg() }

// Events 读取事件台账。
func (s *Service) Events() ([]Event, error) { return s.store.ReadEvents() }

// IsConflict 判断错误是否为冲突落败。
func IsConflict(err error) bool {
	var ce *ConflictError
	return errors.As(err, &ce)
}
