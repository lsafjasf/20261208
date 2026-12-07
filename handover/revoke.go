package handover

// RevokeResult 是一次权限回收 + 自动退回的结果。
type RevokeResult struct {
	File             *RevocationFile
	Steps            []RevocationStep
	Returns          []ReturnRecord
	AffectedHandoffs []string
	Replayed         bool
}

// RevokeUser 按 RevocationOrder 的固定顺序回收用户权限，并在回收完成后
// 把该用户作为接收人的、仍未确认的交接项自动退回原负责人。
// 已完成审批的回执不受影响，继续保留且可校验。重复调用幂等：
// 已回收的权限不会重复出步，已退回的事项不会重复退回。
func (s *Service) RevokeUser(actorID, userID string) (*RevokeResult, error) {
	now := s.clock()
	result := &RevokeResult{}
	err := s.store.withTransaction(func() error {
		org, err := s.store.LoadOrg()
		if err != nil {
			return err
		}
		actor, ok := org.UserByID(actorID)
		if !ok {
			return &ScopeError{Op: string(OpRevoke), Actor: actorID, Reason: "操作人不存在"}
		}
		target, ok := org.UserByID(userID)
		if !ok {
			return ErrNotFound
		}
		if err := Authorize(OpRevoke, actor, AuthContext{}); err != nil {
			return err
		}

		rf, err := s.store.LoadRevocations()
		if err != nil {
			return err
		}
		result.File = rf

		// 1) 按固定顺序逐项回收权限。
		newSteps := 0
		for orderIndex, perm := range RevocationOrder {
			if !target.HasPermission(perm) {
				continue
			}
			step := RevocationStep{
				Seq:        len(rf.Steps) + 1,
				UserID:     userID,
				Permission: perm,
				OrderIndex: orderIndex,
				Status:     "revoked",
				ActorID:    actorID,
				At:         now,
			}
			target.Permissions = removePermission(target.Permissions, perm)
			rf.Steps = append(rf.Steps, step)
			result.Steps = append(result.Steps, step)
			newSteps++
			if err := s.store.AppendEvent(Event{
				Time: now, Type: "permission.revoked", Actor: actorID,
				Detail: map[string]any{
					"user": userID, "permission": string(perm),
					"order_index": orderIndex, "seq": step.Seq,
				},
			}); err != nil {
				return err
			}
		}
		result.Replayed = newSteps == 0
		if err := s.store.SaveOrg(org); err != nil {
			return err
		}

		// 2) 回收后对账：接收人失权，其名下交接单中未确认事项自动退回原负责人。
		hf, err := s.store.LoadHandoffs()
		if err != nil {
			return err
		}
		ef, err := s.store.LoadEffective()
		if err != nil {
			return err
		}
		returnReason := "接收人 " + userID + " 权限已被回收（操作人 " + actorID +
			"），未确认交接项自动退回原负责人"

		for _, h := range hf.Handoffs {
			if h.ToOwnerID != userID || h.Status != HandoffActive {
				continue
			}
			returnedAny := false
			for i := range h.Items {
				item := &h.Items[i]
				if item.Status != ItemPending {
					continue // 已确认/已审批（含回执）保持不变
				}
				if !CanTransitionItem(item.Status, ItemReturned) {
					continue
				}
				ts := now
				item.Status = ItemReturned
				item.ReturnedTo = h.FromOwnerID
				item.ReturnReason = returnReason
				item.ReturnAt = &ts
				rec := ReturnRecord{
					HandoffID:  h.ID,
					ItemID:     item.ID,
					UserID:     userID,
					ReturnedTo: h.FromOwnerID,
					Reason:     "recipient_permission_revoked",
					At:         now,
				}
				rf.Returns = append(rf.Returns, rec)
				result.Returns = append(result.Returns, rec)
				returnedAny = true
				if err := s.store.AppendEvent(Event{
					Time: now, Type: "item.returned", Handoff: h.ID, Actor: actorID,
					Detail: map[string]any{
						"item": item.ID, "returned_to": h.FromOwnerID,
						"reason": "recipient_permission_revoked",
					},
				}); err != nil {
					return err
				}
			}
			if returnedAny {
				h.Status = HandoffReturned
				h.UpdatedAt = now
				result.AffectedHandoffs = append(result.AffectedHandoffs, h.ID)
				if rec, ok := ef.Records[h.CourseID]; ok && rec.HandoffID == h.ID &&
					rec.Status == EffectiveActive {
					rec.Status = EffectiveRolledBack
					ef.Records[h.CourseID] = rec
				}
				if err := s.store.AppendEvent(Event{
					Time: now, Type: "handoff.rolled_back", Handoff: h.ID, Actor: actorID,
					Detail: map[string]any{"recipient": userID, "returned_items": len(result.Returns)},
				}); err != nil {
					return err
				}
			}
		}

		if err := s.store.SaveHandoffs(hf); err != nil {
			return err
		}
		if err := s.store.SaveEffective(ef); err != nil {
			return err
		}
		return s.store.SaveRevocations(rf)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// removePermission 从权限切片中移除指定权限（保持顺序）。
func removePermission(perms []Permission, target Permission) []Permission {
	out := perms[:0]
	for _, p := range perms {
		if p != target {
			out = append(out, p)
		}
	}
	return out
}
