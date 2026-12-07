package feedback

import (
	"errors"
	"sort"
)

// AddResponse 录入一份新答卷：先做本地多义词展开，再按当前编码表编码，
// 编码记录与样本权重在同一把锁、同一次持久化中同步写入；只重算其所在组。
// 已撤回人员被永久拉黑，不能重新进入任何汇总。
func (e *Engine) AddResponse(id, personID, groupID, text string, weight float64) (Response, error) {
	if id == "" {
		return Response{}, ErrEmptyID
	}
	if personID == "" {
		return Response{}, ErrEmptyPerson
	}
	if groupID == "" {
		return Response{}, ErrEmptyGroup
	}
	if text == "" {
		return Response{}, ErrEmptyResponse
	}
	if weight <= 0 {
		weight = 1
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if _, ok := e.responses[id]; ok {
		return Response{}, errors.New("feedback: response id already exists: " + id)
	}
	if withdrawal, blocked := e.blocked[personID]; blocked {
		_ = withdrawal
		return Response{}, ErrPersonBlocked
	}

	now := e.clock.Now()
	topic, sentiment, err := e.coder.Code(e.modelVersion, text)
	if err != nil {
		return Response{}, err
	}
	resp := &Response{
		ID:        id,
		PersonID:  personID,
		GroupID:   groupID,
		Text:      text,
		Weight:    weight,
		Active:    true,
		CreatedAt: now,
		Codings: []Coding{{
			Version:       e.modelVersion,
			Topic:         topic,
			Sentiment:     sentiment,
			ExpandedTerms: e.expander.Expand(text),
			Reason:        "initial coding under " + e.modelVersion,
			At:            now,
		}},
	}
	// 编码表与样本权重同步更新：任一缺失都会让汇总口径不一致。
	e.responses[id] = resp
	e.weights[id] = WeightEntry{
		ResponseID: id,
		PersonID:   personID,
		GroupID:    groupID,
		Weight:     weight,
	}

	recalc, skipped := e.recomputeLocked([]string{groupID})
	e.appendAuditLocked(AuditEntry{
		Action:        "add_response",
		ResponseID:    id,
		PersonID:      personID,
		GroupID:       groupID,
		ToVersion:     e.modelVersion,
		RecalcScope:   recalc,
		SkippedLocked: skipped,
	})
	if err := e.persistLocked(); err != nil {
		return Response{}, err
	}
	return *resp, nil
}

// Withdraw 撤回答卷：记录撤回时点，删除活跃答卷与其权重行（同步），
// 并把该人员加入黑名单。未锁定的所在组立即重算，锁定组保持冻结。
func (e *Engine) Withdraw(id, reason string) (Withdrawal, error) {
	if reason == "" {
		return Withdrawal{}, ErrEmptyReason
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	resp, ok := e.responses[id]
	if !ok {
		return Withdrawal{}, ErrNotFound
	}
	if !resp.Active {
		return Withdrawal{}, ErrAlreadyDone
	}

	now := e.clock.Now()
	groupID := resp.GroupID
	personID := resp.PersonID
	withdrawal := Withdrawal{
		ResponseID: id,
		PersonID:   personID,
		GroupID:    groupID,
		At:         now,
		Reason:     reason,
	}
	e.withdrawals = append(e.withdrawals, withdrawal)
	// 黑名单持久保留：撤回人员不能重新进入任何汇总。
	e.blocked[personID] = withdrawal
	// 软撤回：答卷移出权重表与所有统计，但实体和编码历史保留可回看。
	resp.Active = false
	delete(e.weights, id)

	recalc, skipped := e.recomputeLocked([]string{groupID})
	e.appendAuditLocked(AuditEntry{
		Action:        "withdraw",
		ResponseID:    id,
		PersonID:      personID,
		GroupID:       groupID,
		Reason:        reason,
		RecalcScope:   recalc,
		SkippedLocked: skipped,
	})
	if err := e.persistLocked(); err != nil {
		return Withdrawal{}, err
	}
	return withdrawal, nil
}

// Recode 对单份答卷改码：旧编码原样保留在历史中，新编码追加 reason。
// 仅未锁定的所在组重算；锁定组拒绝改码，避免破坏冻结口径。
func (e *Engine) Recode(id, version, topic, sentiment, reason string) (Coding, error) {
	if reason == "" {
		return Coding{}, ErrEmptyReason
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	resp, ok := e.responses[id]
	if !ok {
		return Coding{}, ErrNotFound
	}
	if !resp.Active {
		return Coding{}, ErrAlreadyDone
	}
	if e.groups[resp.GroupID].Locked {
		return Coding{}, ErrGroupLocked
	}
	if version == "" {
		version = e.modelVersion
	}
	if !e.coder.HasVersion(version) {
		return Coding{}, ErrUnknownVersion
	}

	previous, _ := resp.CurrentCoding()
	coding := Coding{
		Version:       version,
		Topic:         topic,
		Sentiment:     sentiment,
		ExpandedTerms: append([]string(nil), previous.ExpandedTerms...),
		Reason:        reason,
		At:            e.clock.Now(),
	}
	resp.Codings = append(resp.Codings, coding)

	recalc, skipped := e.recomputeLocked([]string{resp.GroupID})
	e.appendAuditLocked(AuditEntry{
		Action:        "recode",
		ResponseID:    id,
		PersonID:      resp.PersonID,
		GroupID:       resp.GroupID,
		Reason:        reason,
		FromVersion:   previous.Version,
		ToVersion:     version,
		RecalcScope:   recalc,
		SkippedLocked: skipped,
	})
	if err := e.persistLocked(); err != nil {
		return Coding{}, err
	}
	return coding, nil
}

// UpgradeModel 把主题模型升级到新编码表版本。未锁定组的活跃答卷按新版本
// 重新编码（旧编码保留可回看）并重算；锁定组完全跳过，维持冻结快照。
func (e *Engine) UpgradeModel(newVersion, reason string) error {
	if reason == "" {
		return ErrEmptyReason
	}
	if !e.coder.HasVersion(newVersion) {
		return ErrUnknownVersion
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	oldVersion := e.modelVersion
	now := e.clock.Now()
	affectedGroups := make(map[string]bool)
	var skippedGroups []string

	ids := make([]string, 0, len(e.responses))
	for id := range e.responses {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		resp := e.responses[id]
		if !resp.Active {
			continue
		}
		if e.groups[resp.GroupID].Locked {
			skippedGroups = append(skippedGroups, resp.GroupID)
			continue
		}
		topic, sentiment, err := e.coder.Code(newVersion, resp.Text)
		if err != nil {
			return err
		}
		resp.Codings = append(resp.Codings, Coding{
			Version:       newVersion,
			Topic:         topic,
			Sentiment:     sentiment,
			ExpandedTerms: e.expander.Expand(resp.Text),
			Reason:        reason,
			At:            now,
		})
		affectedGroups[resp.GroupID] = true
	}

	groups := make([]string, 0, len(affectedGroups))
	for groupID := range affectedGroups {
		groups = append(groups, groupID)
	}
	recalc, skipped := e.recomputeLocked(append(groups, skippedGroups...))
	e.modelVersion = newVersion
	e.appendAuditLocked(AuditEntry{
		Action:        "upgrade_model",
		Reason:        reason,
		FromVersion:   oldVersion,
		ToVersion:     newVersion,
		RecalcScope:   recalc,
		SkippedLocked: skipped,
	})
	return e.persistLocked()
}

// LockGroup 锁定分组：锁定后任何重算都跳过该组，统计保持冻结。
func (e *Engine) LockGroup(groupID string) error {
	if groupID == "" {
		return ErrEmptyGroup
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	state := e.groups[groupID]
	state.Locked = true
	e.groups[groupID] = state
	// 锁定瞬间固化统计快照，锁定期间所有重算都跳过该组。
	e.frozenStats[groupID] = e.rebuildGroupStats(groupID)
	e.appendAuditLocked(AuditEntry{Action: "lock_group", GroupID: groupID})
	return e.persistLocked()
}

// UnlockGroup 解除分组锁定并立即重算该组，使其回到当前口径。
func (e *Engine) UnlockGroup(groupID string) error {
	if groupID == "" {
		return ErrEmptyGroup
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	state := e.groups[groupID]
	state.Locked = false
	e.groups[groupID] = state
	delete(e.frozenStats, groupID)
	recalc, skipped := e.recomputeLocked([]string{groupID})
	e.appendAuditLocked(AuditEntry{
		Action:        "unlock_group",
		GroupID:       groupID,
		RecalcScope:   recalc,
		SkippedLocked: skipped,
	})
	return e.persistLocked()
}
