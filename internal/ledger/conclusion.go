package ledger

import (
	"fmt"
	"strings"
	"time"

	"decisionledger/internal/domain"
)

// LockConclusion 固化结论、参与人证据和当前版本的异议。
// 锁定后新增的相似发言只会进入讨论与相似标注，不会改动这里的任何字段。
func (l *Ledger) LockConclusion(topicID, versionID, text, lockedBy string, evidenceDiscussionIDs []string) (*domain.Conclusion, error) {
	version, err := l.topicVersion(topicID, versionID)
	if err != nil {
		return nil, err
	}
	if !nonEmpty(text, lockedBy) {
		return nil, fmt.Errorf("锁定结论必须提供结论文本与锁定人")
	}
	if len(evidenceDiscussionIDs) == 0 {
		return nil, ErrMissingEvidence
	}
	if version.Conclusion != nil && version.Conclusion.State == domain.TopicLocked {
		return nil, fmt.Errorf("%w: 议题版本 %s 的结论已锁定", ErrInvalidTransition, versionID)
	}
	evidence, err := participantEvidence(version, evidenceDiscussionIDs)
	if err != nil {
		return nil, err
	}

	nextVersion := 1
	var history []domain.ConclusionRevision
	var reopenings []domain.ReopenRecord
	if version.Conclusion != nil {
		nextVersion = version.Conclusion.Version + 1
		history = append(history, version.Conclusion.History...)
		history = append(history, snapshot(version.Conclusion))
		reopenings = append(reopenings, version.Conclusion.Reopenings...)
	}
	now := l.now()
	conclusion := &domain.Conclusion{
		Text:       strings.TrimSpace(text),
		State:      domain.TopicLocked,
		Version:    nextVersion,
		LockedBy:   strings.TrimSpace(lockedBy),
		LockedAt:   now,
		Evidence:   evidence,
		History:    history,
		Reopenings: reopenings,
	}
	version.Conclusion = conclusion
	version.Status = domain.TopicLocked
	ensureVersionDissents(version)
	return conclusion, nil
}

// ReopenConclusion 只负责状态转换；旧结论快照与所有异议均保留。
func (l *Ledger) ReopenConclusion(topicID, versionID, actor, reason, basis string, evidenceDiscussionIDs []string) (*domain.ReopenRecord, error) {
	version, err := l.topicVersion(topicID, versionID)
	if err != nil {
		return nil, err
	}
	if !nonEmpty(actor, reason, basis) || len(evidenceDiscussionIDs) == 0 {
		return nil, ErrMissingBasis
	}
	if version.Conclusion == nil || version.Conclusion.State != domain.TopicLocked {
		return nil, fmt.Errorf("%w: 议题版本 %s 当前没有可重开的锁定结论", ErrInvalidTransition, versionID)
	}
	if err := validateReopenEvidence(topicID, l, evidenceDiscussionIDs); err != nil {
		return nil, err
	}
	now := l.now()
	record := domain.ReopenRecord{
		ID:                    fmt.Sprintf("REOPEN-%s-%d", versionID, len(version.Conclusion.Reopenings)+1),
		TopicID:               topicID,
		TopicVersionID:        versionID,
		Actor:                 strings.TrimSpace(actor),
		Reason:                strings.TrimSpace(reason),
		Basis:                 strings.TrimSpace(basis),
		EvidenceDiscussionIDs: append([]string(nil), evidenceDiscussionIDs...),
		CreatedAt:             now,
	}
	version.Conclusion.Reopenings = append(version.Conclusion.Reopenings, record)
	version.Conclusion.History = append(version.Conclusion.History, reopenedSnapshot(version.Conclusion, now, record.ID))
	version.Conclusion.State = domain.TopicReopened
	version.Status = domain.TopicReopened
	return &record, nil
}

func participantEvidence(version *domain.TopicVersion, discussionIDs []string) ([]domain.ParticipantEvidence, error) {
	byID := map[string]domain.Discussion{}
	for _, discussion := range version.Discussions {
		byID[discussion.ID] = discussion
	}
	evidence := make([]domain.ParticipantEvidence, 0, len(discussionIDs))
	seen := map[string]bool{}
	for _, id := range discussionIDs {
		if seen[id] {
			continue
		}
		discussion, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("参与人证据 %s 不属于议题版本 %s", id, version.ID)
		}
		if discussion.Participant == "" || strings.TrimSpace(discussion.Text) == "" {
			return nil, fmt.Errorf("讨论 %s 缺少参与人或原文，不能作为锁定证据", id)
		}
		seen[id] = true
		evidence = append(evidence, domain.ParticipantEvidence{
			ID:           "EVD-" + version.ID + "-" + id,
			Participant:  discussion.Participant,
			DiscussionID: id,
			Stance:       discussion.Stance,
			Excerpt:      discussion.Text,
		})
	}
	if len(evidence) == 0 {
		return nil, ErrMissingEvidence
	}
	return evidence, nil
}

func validateReopenEvidence(topicID string, l *Ledger, discussionIDs []string) error {
	topic, err := l.topic(topicID)
	if err != nil {
		return err
	}
	known := discussionIDsInTopic(topic)
	for _, id := range discussionIDs {
		if !known[id] {
			return fmt.Errorf("重开证据 %s 不属于稳定议题 %s", id, topicID)
		}
	}
	return nil
}

func discussionIDsInTopic(topic *domain.Topic) map[string]bool {
	ids := map[string]bool{}
	for _, version := range topic.Versions {
		for _, discussion := range version.Discussions {
			ids[discussion.ID] = true
		}
	}
	return ids
}

func ensureVersionDissents(version *domain.TopicVersion) {
	for _, discussion := range version.Discussions {
		if discussion.Stance != domain.StanceOppose || hasDissent(version.Dissents, discussion.ID) {
			continue
		}
		version.Dissents = append(version.Dissents, domain.Dissent{
			DiscussionID: discussion.ID,
			Participant:  discussion.Participant,
			Text:         discussion.Text,
			RecordedAt:   discussion.CreatedAt,
		})
	}
}

func snapshot(conclusion *domain.Conclusion) domain.ConclusionRevision {
	return domain.ConclusionRevision{
		Version:  conclusion.Version,
		Text:     conclusion.Text,
		LockedBy: conclusion.LockedBy,
		LockedAt: conclusion.LockedAt,
		Evidence: append([]domain.ParticipantEvidence(nil), conclusion.Evidence...),
	}
}

func reopenedSnapshot(conclusion *domain.Conclusion, at time.Time, reopenID string) domain.ConclusionRevision {
	result := snapshot(conclusion)
	result.ReopenedAt = at
	result.ReopenID = reopenID
	return result
}
