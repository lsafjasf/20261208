package ledger

import "decisionledger/internal/domain"

// Report 是最终可审计快照；各类原始记录仍分别保存在自己的 JSON 文件中。
type Report struct {
	Schema        string                `json:"schema"`
	Topics        []TopicReport         `json:"topics"`
	Disputes      []domain.Dispute      `json:"disputes"`
	ActionChanges []domain.ActionChange `json:"actionChanges"`
	Tasks         []domain.Task         `json:"tasks"`
	Proposals     []domain.Proposal     `json:"proposals"`
}

type TopicReport struct {
	TopicID      string           `json:"topicId"`
	Title        string           `json:"title"`
	Versions     []VersionReport  `json:"versions"`
	Similarity   []SimilarityNote `json:"similarityNotes"`
	Dissents     []domain.Dissent `json:"dissents"`
	OpenDisputes []domain.Dispute `json:"openDisputes"`
}

type VersionReport struct {
	ID                string                      `json:"id"`
	Version           int                         `json:"version"`
	MeetingID         string                      `json:"meetingId"`
	PreviousVersionID string                      `json:"previousVersionId,omitempty"`
	Status            string                      `json:"status"`
	DiscussionCount   int                         `json:"discussionCount"`
	Conclusion        *domain.Conclusion          `json:"conclusion,omitempty"`
	ConclusionHistory []domain.ConclusionRevision `json:"conclusionHistory,omitempty"`
	Reopenings        []domain.ReopenRecord       `json:"reopenings,omitempty"`
	Dissents          []domain.Dissent            `json:"dissents"`
}

type SimilarityNote struct {
	DiscussionID string  `json:"discussionId"`
	Participant  string  `json:"participant"`
	TargetID     string  `json:"targetId"`
	Kind         string  `json:"kind"`
	Score        float64 `json:"score"`
}

// BuildReport 只读取内存状态，不修改任何记录。
func (l *Ledger) BuildReport() Report {
	report := Report{
		Schema:        domain.Schema,
		Disputes:      append([]domain.Dispute(nil), l.state.Disputes...),
		ActionChanges: append([]domain.ActionChange(nil), l.state.ActionChanges...),
		Tasks:         append([]domain.Task(nil), l.state.Tasks...),
		Proposals:     append([]domain.Proposal(nil), l.state.Proposals...),
	}
	for _, topic := range l.state.Topics {
		topicReport := TopicReport{
			TopicID:  topic.ID,
			Title:    topic.Title,
			Versions: make([]VersionReport, 0, len(topic.Versions)),
		}
		for _, version := range topic.Versions {
			vr := VersionReport{
				ID:                version.ID,
				Version:           version.Version,
				MeetingID:         version.MeetingID,
				PreviousVersionID: version.PreviousVersionID,
				Status:            version.Status,
				DiscussionCount:   len(version.Discussions),
				Dissents:          append([]domain.Dissent(nil), version.Dissents...),
			}
			if version.Conclusion != nil {
				conclusion := *version.Conclusion
				vr.Conclusion = &conclusion
				vr.ConclusionHistory = append([]domain.ConclusionRevision(nil), version.Conclusion.History...)
				vr.Reopenings = append([]domain.ReopenRecord(nil), version.Conclusion.Reopenings...)
			}
			topicReport.Versions = append(topicReport.Versions, vr)
			for _, discussion := range version.Discussions {
				for _, match := range discussion.Similar {
					topicReport.Similarity = append(topicReport.Similarity, SimilarityNote{
						DiscussionID: discussion.ID,
						Participant:  discussion.Participant,
						TargetID:     match.TargetID,
						Kind:         match.Kind,
						Score:        match.Score,
					})
				}
			}
			topicReport.Dissents = append(topicReport.Dissents, version.Dissents...)
		}
		for _, dispute := range l.state.Disputes {
			if dispute.TopicID == topic.ID && dispute.Status == domain.DisputeOpen {
				topicReport.OpenDisputes = append(topicReport.OpenDisputes, dispute)
			}
		}
		report.Topics = append(report.Topics, topicReport)
	}
	return report
}
