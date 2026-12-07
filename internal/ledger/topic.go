package ledger

import (
	"fmt"
	"strings"

	"decisionledger/internal/domain"
	"decisionledger/internal/similar"
)

// AddMeeting 追加一次会议快照，并把该会议中的议题版本归并到稳定议题。
func (l *Ledger) AddMeeting(meeting domain.MeetingVersion, version domain.TopicVersion) (*domain.TopicVersion, error) {
	if !nonEmpty(meeting.MeetingID, meeting.Title, version.ID, version.TopicID) {
		return nil, fmt.Errorf("会议或议题版本缺少标识")
	}
	topic, err := l.topic(version.TopicID)
	if err != nil {
		return nil, err
	}
	next := len(topic.Versions) + 1
	if version.Version == 0 {
		version.Version = next
	}
	if version.Version != next {
		return nil, fmt.Errorf("%w: 议题 %s 下一版本应为 %d，得到 %d",
			ErrInvalidTransition, topic.ID, next, version.Version)
	}
	if version.MeetingID == "" {
		version.MeetingID = meeting.MeetingID
	}
	if version.MeetingID != meeting.MeetingID {
		return nil, fmt.Errorf("议题版本 %s 的会议 %s 与会议快照 %s 不一致",
			version.ID, version.MeetingID, meeting.MeetingID)
	}
	if len(topic.Versions) > 0 {
		previous := topic.Versions[len(topic.Versions)-1]
		if version.PreviousVersionID == "" {
			version.PreviousVersionID = previous.ID
		}
		if version.PreviousVersionID != previous.ID {
			return nil, fmt.Errorf("议题 %s 的版本必须连接上一版本 %s", topic.ID, previous.ID)
		}
	}
	if duplicateVersionID(topic, version.ID) {
		return nil, fmt.Errorf("议题版本 ID 重复: %s", version.ID)
	}

	seen := discussionIDs(topic)
	for index := range version.Discussions {
		d := &version.Discussions[index]
		if d.ID == "" || d.Participant == "" || strings.TrimSpace(d.Text) == "" {
			return nil, fmt.Errorf("议题版本 %s 的讨论缺少 id/participant/text", version.ID)
		}
		if _, ok := seen[d.ID]; ok {
			return nil, fmt.Errorf("讨论 ID 重复: %s", d.ID)
		}
		seen[d.ID] = true
		d.TopicID = topic.ID
		d.TopicVersionID = version.ID
		d.MeetingID = meeting.MeetingID
		if d.CreatedAt.IsZero() {
			d.CreatedAt = l.now()
		}
		d.Similar = l.findSimilarities(topic, d.Text)
	}
	if version.CreatedAt.IsZero() {
		version.CreatedAt = l.now()
	}

	meeting.TopicIDs = mergeStrings(meeting.TopicIDs, topic.ID)
	meeting.TopicVersionIDs = mergeStrings(meeting.TopicVersionIDs, version.ID)
	if meeting.Version == 0 {
		meeting.Version = l.nextMeetingVersion(meeting.MeetingID)
	}
	if meeting.ID == "" {
		meeting.ID = fmt.Sprintf("MTV-%s-V%d", meeting.MeetingID, meeting.Version)
	}
	if meeting.CreatedAt.IsZero() {
		meeting.CreatedAt = l.now()
	}
	for _, existing := range l.state.Meetings {
		if existing.ID == meeting.ID {
			return nil, fmt.Errorf("会议版本 ID 重复: %s", meeting.ID)
		}
	}

	l.state.Meetings = append(l.state.Meetings, meeting)
	l.recordStances(&version)
	topic.Versions = append(topic.Versions, version)
	return &topic.Versions[len(topic.Versions)-1], nil
}

// AddDiscussion 只追加讨论并重新标注相似度；即使已有锁定结论也不会改写。
func (l *Ledger) AddDiscussion(topicID, versionID string, d domain.Discussion) (*domain.Discussion, error) {
	topic, err := l.topic(topicID)
	if err != nil {
		return nil, err
	}
	version, err := l.topicVersion(topicID, versionID)
	if err != nil {
		return nil, err
	}
	if d.ID == "" || d.Participant == "" || strings.TrimSpace(d.Text) == "" {
		return nil, fmt.Errorf("讨论缺少 id/participant/text")
	}
	if discussionIDs(topic)[d.ID] {
		return nil, fmt.Errorf("讨论 ID 重复: %s", d.ID)
	}
	d.TopicID = topicID
	d.TopicVersionID = versionID
	d.MeetingID = version.MeetingID
	if d.CreatedAt.IsZero() {
		d.CreatedAt = l.now()
	}
	d.Similar = l.findSimilarities(topic, d.Text)
	version.Discussions = append(version.Discussions, d)
	l.recordStance(topic.ID, version.ID, version.MeetingID, &version.Discussions[len(version.Discussions)-1], version)
	return &version.Discussions[len(version.Discussions)-1], nil
}

func (l *Ledger) findSimilarities(topic *domain.Topic, text string) []domain.Similarity {
	candidates := make([]similar.Candidate, 0)
	kinds := map[string]string{}
	for _, version := range topic.Versions {
		for _, discussion := range version.Discussions {
			candidates = append(candidates, similar.Candidate{ID: discussion.ID, Text: discussion.Text})
			kinds[discussion.ID] = "discussion"
		}
		if version.Conclusion != nil {
			id := conclusionCandidateID(version.ID)
			candidates = append(candidates, similar.Candidate{ID: id, Text: version.Conclusion.Text})
			kinds[id] = "conclusion"
		}
	}
	matches := similar.Find(text, candidates, similar.DefaultThreshold)
	result := make([]domain.Similarity, 0, len(matches))
	for _, match := range matches {
		result = append(result, domain.Similarity{
			TargetID: match.TargetID,
			Kind:     kinds[match.TargetID],
			Score:    match.Score,
		})
	}
	return result
}

func (l *Ledger) recordStances(version *domain.TopicVersion) {
	for index := range version.Discussions {
		d := &version.Discussions[index]
		l.recordStance(version.TopicID, version.ID, version.MeetingID, d, version)
	}
}

func (l *Ledger) recordStance(topicID, versionID, meetingID string, d *domain.Discussion, version *domain.TopicVersion) {
	switch d.Stance {
	case domain.StanceOppose:
		if !hasDissent(version.Dissents, d.ID) {
			version.Dissents = append(version.Dissents, domain.Dissent{
				DiscussionID: d.ID,
				Participant:  d.Participant,
				Text:         d.Text,
				RecordedAt:   d.CreatedAt,
			})
		}
		attachToOpenDispute(l, topicID, versionID, meetingID, d.ID, false)
	case domain.StanceSupport:
		attachToOpenDispute(l, topicID, versionID, meetingID, d.ID, true)
	}
}

func attachToOpenDispute(l *Ledger, topicID, versionID, meetingID, discussionID string, support bool) {
	for index := range l.state.Disputes {
		d := &l.state.Disputes[index]
		if d.TopicID != topicID || d.Status != domain.DisputeOpen {
			continue
		}
		if support {
			d.SupportDiscussionIDs = appendUnique(d.SupportDiscussionIDs, discussionID)
		} else {
			d.OppositionDiscussionIDs = appendUnique(d.OppositionDiscussionIDs, discussionID)
		}
		if d.TopicVersionID == "" {
			d.TopicVersionID = versionID
		}
		if d.MeetingID == "" {
			d.MeetingID = meetingID
		}
		return
	}
}

func (l *Ledger) nextMeetingVersion(meetingID string) int {
	next := 1
	for _, meeting := range l.state.Meetings {
		if meeting.MeetingID == meetingID && meeting.Version >= next {
			next = meeting.Version + 1
		}
	}
	return next
}

func discussionIDs(topic *domain.Topic) map[string]bool {
	ids := map[string]bool{}
	for _, version := range topic.Versions {
		for _, discussion := range version.Discussions {
			ids[discussion.ID] = true
		}
	}
	return ids
}

func duplicateVersionID(topic *domain.Topic, id string) bool {
	for _, version := range topic.Versions {
		if version.ID == id {
			return true
		}
	}
	return false
}

func hasDissent(dissents []domain.Dissent, discussionID string) bool {
	for _, dissent := range dissents {
		if dissent.DiscussionID == discussionID {
			return true
		}
	}
	return false
}

func mergeStrings(values []string, extra string) []string {
	if contains(values, extra) {
		return values
	}
	return append(values, extra)
}

func conclusionCandidateID(versionID string) string {
	return "CONCL-" + versionID
}
