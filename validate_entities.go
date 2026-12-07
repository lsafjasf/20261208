package decisionchain

import "strings"

func checkMeetings(ds *Dataset, idx *Index, overlaps []Overlap, collector *issueCollector) {
	overlapPairs := map[string]struct{}{}
	for _, overlap := range overlaps {
		overlapPairs[overlap.MeetingID+"|"+overlap.FirstID+"|"+overlap.SecondID] = struct{}{}
		overlapPairs[overlap.MeetingID+"|"+overlap.SecondID+"|"+overlap.FirstID] = struct{}{}
	}
	for _, meeting := range ds.Meetings {
		if _, err := parseTimestamp(meeting.HeldAt); err != nil {
			collector.errorf("invalid_timestamp", "会议 %s 的 heldAt 无法解析：%v", meeting.ID, err)
		}
		for _, utterance := range meeting.Utterances {
			if utterance.MeetingID != meeting.ID {
				collector.errorf("utterance_meeting_mismatch", "发言 %s 的 meetingId=%s 与父会议 %s 不一致", utterance.ID, utterance.MeetingID, meeting.ID)
			}
			if _, err := utteranceInterval(&utterance); err != nil {
				collector.errorf("invalid_timestamp", "%v", err)
			}
			for _, otherID := range utterance.OverlapOf {
				other := idx.Utterances[otherID]
				if other == nil {
					collector.errorf("overlap_reference_missing", "发言 %s 声明的重叠发言 %s 不存在", utterance.ID, otherID)
					continue
				}
				if !containsString(other.OverlapOf, utterance.ID) {
					collector.errorf("overlap_declaration_not_reciprocal", "发言 %s 与 %s 的 overlapOf 声明不是双向保留", utterance.ID, otherID)
				}
				key := meeting.ID + "|" + utterance.ID + "|" + otherID
				if _, detected := overlapPairs[key]; !detected {
					collector.warningf("overlap_interval_mismatch", "发言 %s 与 %s 声明重叠，但时间区间检测未发现交集", utterance.ID, otherID)
				}
			}
		}
	}
}

func checkActions(ds *Dataset, idx *Index, collector *issueCollector) {
	for _, action := range ds.Actions {
		missing := []string{}
		if strings.TrimSpace(action.Owner) == "" {
			missing = append(missing, "owner")
		}
		if strings.TrimSpace(action.DueAt) == "" {
			missing = append(missing, "dueAt")
		}
		if strings.TrimSpace(action.DueBasis) == "" {
			missing = append(missing, "dueBasis")
		}
		if len(missing) > 0 {
			collector.errorf("action_traceability_missing", "行动 %s 缺少可追溯字段：%s", action.ID, strings.Join(missing, ","))
		}
		if action.DueAt != "" {
			if _, err := parseTimestamp(action.DueAt); err != nil {
				collector.errorf("invalid_timestamp", "行动 %s 的 dueAt 无法解析：%v", action.ID, err)
			}
		}
		for _, evidenceID := range action.DueBasisEvidenceIDs {
			if _, ok := idx.Evidence[evidenceID]; !ok {
				collector.errorf("missing_evidence", "行动 %s 的截止依据证据 %s 不存在", action.ID, evidenceID)
			}
		}
		for _, utteranceID := range action.SourceUtteranceIDs {
			if _, ok := idx.Utterances[utteranceID]; !ok {
				collector.errorf("missing_utterance", "行动 %s 的来源发言 %s 不存在", action.ID, utteranceID)
			}
		}
		if len(actionImplementationDecisions(idx, action.ID)) == 0 {
			collector.warningf("action_without_decision", "行动 %s 没有 action_implements_decision 连接，无法参与撤销传播", action.ID)
		}
		for _, entry := range action.History {
			if _, err := parseTimestamp(entry.At); err != nil {
				collector.errorf("invalid_timestamp", "行动 %s 历史时间 %s 无法解析：%v", action.ID, entry.At, err)
			}
			if strings.TrimSpace(entry.To) == "" {
				collector.errorf("history_status_missing", "行动 %s 存在没有目标状态的历史记录", action.ID)
			}
		}
	}
}

func checkAdjustments(ds *Dataset, idx *Index, collector *issueCollector) {
	changesByTrigger := map[string][]Change{}
	for _, change := range ds.Changes {
		if change.TriggerID != "" {
			changesByTrigger[change.TriggerID] = append(changesByTrigger[change.TriggerID], change)
		}
	}
	for _, adjustment := range ds.Adjustments {
		if adjustment.Actor == "" || adjustment.At == "" || adjustment.EntityID == "" || adjustment.Field == "" || adjustment.NewValue == "" {
			collector.errorf("adjustment_incomplete", "人工调整 %s 缺少操作人、时间、实体、字段或新值", adjustment.ID)
		}
		if _, err := parseTimestamp(adjustment.At); err != nil {
			collector.errorf("invalid_timestamp", "人工调整 %s 的时间无法解析：%v", adjustment.ID, err)
		}
		if !idx.EntityExists(adjustment.EntityType, adjustment.EntityID) {
			collector.errorf("adjustment_entity_missing", "人工调整 %s 指向的 %s:%s 不存在", adjustment.ID, adjustment.EntityType, adjustment.EntityID)
		}
		if adjustment.Field == "dueAt" {
			if _, err := parseTimestamp(adjustment.OldValue); err != nil {
				collector.errorf("adjustment_timestamp_invalid", "人工调整 %s 的 oldValue 不是 RFC3339 时间：%v", adjustment.ID, err)
			}
			if _, err := parseTimestamp(adjustment.NewValue); err != nil {
				collector.errorf("adjustment_timestamp_invalid", "人工调整 %s 的 newValue 不是 RFC3339 时间：%v", adjustment.ID, err)
			}
		}
		if len(changesByTrigger[adjustment.ID]) == 0 {
			collector.errorf("adjustment_without_change", "人工调整 %s 没有对应的 changes.json 审计记录", adjustment.ID)
		}
		if strings.TrimSpace(adjustment.Basis) == "" || strings.TrimSpace(adjustment.Reason) == "" {
			collector.errorf("adjustment_basis_missing", "人工调整 %s 必须保留原因和依据", adjustment.ID)
		}
	}
}
