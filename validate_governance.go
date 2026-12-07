package decisionchain

import (
	"strings"
)

func checkGovernance(ds *Dataset, idx *Index, collector *issueCollector) {
	for _, candidate := range ds.Candidates {
		if _, ok := idx.Meetings[candidate.MeetingID]; !ok {
			collector.errorf("candidate_meeting_missing", "候选 %s 指向的会议 %s 不存在", candidate.ID, candidate.MeetingID)
		}
		for _, utteranceID := range candidate.SourceIDs {
			utterance := idx.Utterances[utteranceID]
			if utterance == nil {
				collector.errorf("missing_utterance", "候选 %s 的来源发言 %s 不存在", candidate.ID, utteranceID)
				continue
			}
			if utterance.MeetingID != candidate.MeetingID {
				collector.errorf("candidate_source_cross_meeting", "候选 %s 的来源发言 %s 属于 %s，不属于候选会议 %s", candidate.ID, utteranceID, utterance.MeetingID, candidate.MeetingID)
			}
		}
		if candidate.Status != "confirmed" {
			continue
		}
		if candidate.Confirmation == nil {
			collector.errorf("confirmation_missing", "已确认候选 %s 缺少 confirmation", candidate.ID)
		} else {
			validateConfirmation(candidate.Confirmation, idx, collector, "候选 "+candidate.ID)
		}
		if candidate.DecisionID == "" {
			collector.errorf("decision_link_missing", "已确认候选 %s 没有生成 decisionId", candidate.ID)
		} else if decision := idx.Decisions[candidate.DecisionID]; decision == nil {
			collector.errorf("decision_missing", "候选 %s 指向的决定 %s 不存在", candidate.ID, candidate.DecisionID)
		} else if decision.CandidateID != candidate.ID {
			collector.errorf("candidate_decision_not_reciprocal", "候选 %s 与决定 %s 的 candidateId/decisionId 未双向对应", candidate.ID, decision.ID)
		}
	}

	for _, decision := range ds.Decisions {
		if _, ok := idx.Meetings[decision.MeetingID]; !ok {
			collector.errorf("decision_meeting_missing", "决定 %s 指向的会议 %s 不存在", decision.ID, decision.MeetingID)
		}
		if decision.CandidateID == "" {
			collector.errorf("candidate_link_missing", "决定 %s 没有 candidateId；临时讨论不能直接升级为决定", decision.ID)
		} else if candidate := idx.Candidates[decision.CandidateID]; candidate == nil {
			collector.errorf("candidate_missing", "决定 %s 指向的候选 %s 不存在", decision.ID, decision.CandidateID)
		} else if candidate.DecisionID != decision.ID {
			collector.errorf("candidate_decision_not_reciprocal", "决定 %s 与候选 %s 的关联未双向对应", decision.ID, candidate.ID)
		}
		if decision.Confirmation == nil {
			collector.errorf("confirmation_missing", "决定 %s 缺少明确确认记录", decision.ID)
		} else {
			validateConfirmation(decision.Confirmation, idx, collector, "决定 "+decision.ID)
		}
		decisionUtterances := linkTargets(idx.LinksFrom("decision", decision.ID, "decision_from_utterance"), "utterance")
		var confirmationUtterances []string
		if decision.Confirmation != nil {
			confirmationUtterances = decision.Confirmation.SourceUtteranceIDs
			if !sameStringSet(decisionUtterances, confirmationUtterances) {
				collector.errorf("confirmation_link_mismatch", "决定 %s 的确认发言连接 %v 与 confirmation.sourceUtteranceIds %v 不一致", decision.ID, decisionUtterances, confirmationUtterances)
			}
		}
		evidenceLinks := linkTargets(idx.LinksFrom("decision", decision.ID, "decision_supported_by_evidence"), "evidence")
		if len(evidenceLinks) == 0 {
			collector.errorf("approval_evidence_missing", "决定 %s 没有 decision_supported_by_evidence 批准依据连接", decision.ID)
		}
		if decision.Confirmation != nil && !sameStringSet(evidenceLinks, decision.Confirmation.ApprovalEvidenceIDs) {
			collector.errorf("approval_link_mismatch", "决定 %s 的证据连接 %v 与 confirmation.approvalEvidenceIds %v 不一致", decision.ID, evidenceLinks, decision.Confirmation.ApprovalEvidenceIDs)
		}
	}
}

func validateConfirmation(confirmation *Confirmation, idx *Index, collector *issueCollector, context string) {
	if strings.TrimSpace(confirmation.Confirmer) == "" {
		collector.errorf("confirmer_missing", "%s 的确认记录缺少 confirmer", context)
	}
	if _, err := parseTimestamp(confirmation.ConfirmedAt); err != nil {
		collector.errorf("invalid_timestamp", "%s 的 confirmedAt 无法解析：%v", context, err)
	}
	if !strings.Contains(confirmation.Note, "明确确认") {
		collector.errorf("confirmation_not_explicit", "%s 的确认说明未包含“明确确认”语义，不能把临时讨论升级为决定", context)
	}
	if len(confirmation.SourceUtteranceIDs) == 0 {
		collector.errorf("confirmation_source_missing", "%s 的确认记录没有来源发言", context)
	}
	for _, utteranceID := range confirmation.SourceUtteranceIDs {
		if _, ok := idx.Utterances[utteranceID]; !ok {
			collector.errorf("missing_utterance", "%s 的确认来源发言 %s 不存在", context, utteranceID)
		}
	}
	for _, evidenceID := range confirmation.ApprovalEvidenceIDs {
		if _, ok := idx.Evidence[evidenceID]; !ok {
			collector.errorf("missing_evidence", "%s 的批准依据证据 %s 不存在", context, evidenceID)
		}
	}
}

func linkTargets(links []Link, wantedType string) []string {
	result := make([]string, 0, len(links))
	for _, link := range links {
		if link.ToType == wantedType {
			result = append(result, link.ToID)
		}
	}
	return UniqueStrings(result)
}

func sameStringSet(a, b []string) bool {
	return equalStringSet(UniqueStrings(a), UniqueStrings(b))
}

func equalStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func checkDependencyCycles(idx *Index, collector *issueCollector) {
	dependencies, _ := decisionDependencyGraph(idx)
	state := map[string]int{}
	var visit func(string)
	visit = func(id string) {
		state[id] = 1
		for _, next := range dependencies[id] {
			switch state[next] {
			case 1:
				collector.errorf("decision_dependency_cycle", "决定依赖图在 %s -> %s 处成环；撤销传播无法定义唯一影响链", id, next)
			case 0:
				visit(next)
			}
		}
		state[id] = 2
	}
	for _, decision := range idx.Dataset.Decisions {
		if state[decision.ID] == 0 {
			visit(decision.ID)
		}
	}
}
