package feedback

import "sort"

// Stats 返回分组当前统计。未锁定组按当前状态即时重建；锁定组返回锁定时
// 固化的冻结快照，后续撤回、改码、模型升级都不改变它。
func (e *Engine) Stats(groupID string) (GroupStats, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if frozen, ok := e.frozenStats[groupID]; ok {
		return frozen, true
	}
	if _, ok := e.groups[groupID]; !ok {
		// 组可能还没显式创建：只要存在该组的活跃答卷也允许查询。
		hasResponse := false
		for _, resp := range e.responses {
			if resp.GroupID == groupID {
				hasResponse = true
				break
			}
		}
		if !hasResponse {
			return GroupStats{}, false
		}
	}
	return e.rebuildGroupStats(groupID), true
}

// AllStats 返回所有出现过的分组统计，按组 ID 排序。
func (e *Engine) AllStats() []GroupStats {
	e.mu.Lock()
	defer e.mu.Unlock()
	groupSet := make(map[string]bool)
	for groupID := range e.groups {
		groupSet[groupID] = true
	}
	for _, resp := range e.responses {
		groupSet[resp.GroupID] = true
	}
	groups := make([]string, 0, len(groupSet))
	for groupID := range groupSet {
		groups = append(groups, groupID)
	}
	sort.Strings(groups)
	result := make([]GroupStats, 0, len(groups))
	for _, groupID := range groups {
		if frozen, ok := e.frozenStats[groupID]; ok {
			result = append(result, frozen)
			continue
		}
		result = append(result, e.rebuildGroupStats(groupID))
	}
	return result
}

// GetResponse 返回答卷的副本（含完整编码历史）。
func (e *Engine) GetResponse(id string) (Response, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	resp, ok := e.responses[id]
	if !ok {
		return Response{}, false
	}
	return cloneResponse(resp), true
}

// CodingHistory 返回某份答卷的全部编码版本（含已撤回答卷的历史编码）。
// 撤回答卷已从活跃集合删除，因此历史从审计留痕之外的快照中无法获取时，
// 调用方可通过 Withdrawals 确认其撤回时点；活跃答卷的历史在此完整返回。
func (e *Engine) CodingHistory(id string) ([]Coding, bool) {
	resp, ok := e.GetResponse(id)
	if !ok {
		return nil, false
	}
	return append([]Coding(nil), resp.Codings...), true
}

// Withdrawals 返回全部撤回留痕（含撤回时点），按时间顺序排列。
func (e *Engine) Withdrawals() []Withdrawal {
	e.mu.Lock()
	defer e.mu.Unlock()
	result := make([]Withdrawal, len(e.withdrawals))
	copy(result, e.withdrawals)
	return result
}

// IsBlocked 报告某人员是否因撤回而被禁止重新进入汇总。
func (e *Engine) IsBlocked(personID string) (Withdrawal, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	withdrawal, ok := e.blocked[personID]
	return withdrawal, ok
}

// Weights 返回样本权重表副本，与编码表保持同步后的当前状态。
func (e *Engine) Weights() []WeightEntry {
	e.mu.Lock()
	defer e.mu.Unlock()
	ids := make([]string, 0, len(e.weights))
	for id := range e.weights {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	result := make([]WeightEntry, 0, len(ids))
	for _, id := range ids {
		result = append(result, e.weights[id])
	}
	return result
}

// AuditLog 返回统一审计日志副本，撤回时点、改码理由、重算范围都在其中。
func (e *Engine) AuditLog() []AuditEntry {
	e.mu.Lock()
	defer e.mu.Unlock()
	result := make([]AuditEntry, len(e.audit))
	copy(result, e.audit)
	return result
}

// ModelVersion 返回当前生效的编码表（主题模型）版本。
func (e *Engine) ModelVersion() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.modelVersion
}

// IsGroupLocked 报告分组锁定状态。
func (e *Engine) IsGroupLocked(groupID string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.groups[groupID].Locked
}

func cloneResponse(resp *Response) Response {
	copied := *resp
	copied.Codings = append([]Coding(nil), resp.Codings...)
	for i := range copied.Codings {
		copied.Codings[i].ExpandedTerms = append(
			[]string(nil), resp.Codings[i].ExpandedTerms...)
	}
	return copied
}
