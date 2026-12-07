package domain

import "time"

// Schema 写入所有导出的 JSON，便于识别文件版本。
const Schema = "decisionledger/v1"

const (
	StanceProposal = "proposal"
	StanceSupport  = "support"
	StanceOppose   = "oppose"
	StanceNeutral  = "neutral"
)

const (
	TopicDiscussing = "discussing"
	TopicLocked     = "conclusion_locked"
	TopicReopened   = "reopened"
)

// Discussion 是一次会议中的原始发言。发言只追加，不因锁定或归并而改写。
type Discussion struct {
	ID             string       `json:"id"`
	TopicID        string       `json:"topicId"`
	TopicVersionID string       `json:"topicVersionId"`
	MeetingID      string       `json:"meetingId"`
	Participant    string       `json:"participant"`
	Text           string       `json:"text"`
	Stance         string       `json:"stance"`
	CreatedAt      time.Time    `json:"createdAt"`
	Similar        []Similarity `json:"similar,omitempty"`
}

// Similarity 只记录近似措辞的定位和分值，不代表自动合并或改写结论。
type Similarity struct {
	TargetID string  `json:"targetId"`
	Kind     string  `json:"kind"` // discussion | conclusion
	Score    float64 `json:"score"`
}

// ParticipantEvidence 是锁定结论时固化下来的参与人证据。
type ParticipantEvidence struct {
	ID           string `json:"id"`
	Participant  string `json:"participant"`
	DiscussionID string `json:"discussionId"`
	Stance       string `json:"stance"`
	Excerpt      string `json:"excerpt"`
}

// ConclusionRevision 是不可变的历史结论快照。
type ConclusionRevision struct {
	Version    int                   `json:"version"`
	Text       string                `json:"text"`
	LockedBy   string                `json:"lockedBy"`
	LockedAt   time.Time             `json:"lockedAt"`
	Evidence   []ParticipantEvidence `json:"evidence"`
	ReopenedAt time.Time             `json:"reopenedAt,omitempty"`
	ReopenID   string                `json:"reopenId,omitempty"`
}

// ReopenRecord 说明结论为何重开。Reason 与 Basis 都必须有内容。
type ReopenRecord struct {
	ID                    string    `json:"id"`
	TopicID               string    `json:"topicId"`
	TopicVersionID        string    `json:"topicVersionId"`
	Actor                 string    `json:"actor"`
	Reason                string    `json:"reason"`
	Basis                 string    `json:"basis"`
	EvidenceDiscussionIDs []string  `json:"evidenceDiscussionIds"`
	CreatedAt             time.Time `json:"createdAt"`
}

// Conclusion 保存当前结论与被重开前的历史。状态重开不会删除旧结论或异议。
type Conclusion struct {
	Text       string                `json:"text"`
	State      string                `json:"state"` // locked | reopened
	Version    int                   `json:"version"`
	LockedBy   string                `json:"lockedBy"`
	LockedAt   time.Time             `json:"lockedAt"`
	Evidence   []ParticipantEvidence `json:"evidence"`
	History    []ConclusionRevision  `json:"history,omitempty"`
	Reopenings []ReopenRecord        `json:"reopenings,omitempty"`
}

// Dissent 是明确反对意见的持久化副本。结论锁定不改变它的存在。
type Dissent struct {
	DiscussionID string    `json:"discussionId"`
	Participant  string    `json:"participant"`
	Text         string    `json:"text"`
	RecordedAt   time.Time `json:"recordedAt"`
}

// TopicVersion 归并同一稳定议题在一次会议中的讨论与结论。
type TopicVersion struct {
	ID                string       `json:"id"`
	TopicID           string       `json:"topicId"`
	Version           int          `json:"version"`
	MeetingID         string       `json:"meetingId"`
	PreviousVersionID string       `json:"previousVersionId,omitempty"`
	Status            string       `json:"status"`
	Discussions       []Discussion `json:"discussions"`
	Conclusion        *Conclusion  `json:"conclusion,omitempty"`
	Dissents          []Dissent    `json:"dissents"`
	CreatedAt         time.Time    `json:"createdAt"`
}

// Topic 以稳定 TopicID 串联跨会议的全部版本。
type Topic struct {
	ID       string         `json:"id"`
	Title    string         `json:"title"`
	Versions []TopicVersion `json:"versions"`
}
