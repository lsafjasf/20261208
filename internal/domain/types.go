package domain

import (
	"time"
)

// Project 是一节课的完整整理工程，整体序列化为一个 JSON 文件。
type Project struct {
	SchemaVersion int        `json:"schemaVersion"`
	ID            string     `json:"id"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	Audio         Audio      `json:"audio"`
	Timeline      Timeline   `json:"timeline"`
	Transcript    Transcript `json:"transcript"`
	Summary       Summary    `json:"summary"`
	Events        []Event    `json:"events,omitempty"`
}

type Audio struct {
	Name       string `json:"name"`
	DurationMS int64  `json:"durationMs"`
}

// Timeline 保存人工锁定的时间坐标，重转写不会覆盖它。
type Timeline struct {
	Locked bool        `json:"locked"`
	At     time.Time   `json:"at,omitempty"`
	Ranges []TimeRange `json:"ranges"`
}

type TimeRange struct {
	ID      string `json:"id"`
	StartMS int64  `json:"startMs"`
	EndMS   int64  `json:"endMs"`
	Note    string `json:"note,omitempty"`
	// Overlap/OverlapOf 标明这是人工安排的重叠发言，
	// 校验时允许它与指定区间交叠，其他意外重叠仍会被拒绝。
	Overlap   bool   `json:"overlap,omitempty"`
	OverlapOf string `json:"overlapOf,omitempty"`
}

func (r TimeRange) Start() time.Duration { return time.Duration(r.StartMS) * time.Millisecond }
func (r TimeRange) End() time.Duration   { return time.Duration(r.EndMS) * time.Millisecond }

// Overlaps 判断两个时间区间是否相交（端点相接不算重叠）。
func (r TimeRange) Overlaps(other TimeRange) bool {
	return r.StartMS < other.EndMS && other.StartMS < r.EndMS
}

type Segment struct {
	ID        string    `json:"id"`
	Speaker   string    `json:"speaker"`
	StartMS   int64     `json:"startMs"`
	EndMS     int64     `json:"endMs"`
	Text      string    `json:"text"`
	Overlap   bool      `json:"overlap,omitempty"`
	OverlapOf string    `json:"overlapOf,omitempty"`
	Revision  int       `json:"revision"`
	EditedAt  time.Time `json:"editedAt,omitempty"`
}

type Adjustment struct {
	SegmentID string    `json:"segmentId"`
	OldStart  int64     `json:"oldStartMs"`
	OldEnd    int64     `json:"oldEndMs"`
	NewStart  int64     `json:"newStartMs"`
	NewEnd    int64     `json:"newEndMs"`
	At        time.Time `json:"at"`
	Reason    string    `json:"reason,omitempty"`
}

type Transcript struct {
	Segments    []Segment    `json:"segments"`
	Adjustments []Adjustment `json:"adjustments,omitempty"`
}

// Summary 同时保留当前版本和历史版本，重新生成前旧版本会先落盘。
type Summary struct {
	Current  *SummaryVersion  `json:"current,omitempty"`
	History  []SummaryVersion `json:"history,omitempty"`
	Approved bool             `json:"approved"`
}

type SummaryVersion struct {
	Revision    int                `json:"revision"`
	GeneratedAt time.Time          `json:"generatedAt"`
	Source      string             `json:"source"`
	Paragraphs  []SummaryParagraph `json:"paragraphs"`
}

type SummaryParagraph struct {
	ID         string   `json:"id"`
	Text       string   `json:"text"`
	SegmentIDs []string `json:"segmentIds"`
	Status     string   `json:"status"`
	Note       string   `json:"note,omitempty"`
}

type Event struct {
	At      time.Time   `json:"at"`
	Kind    string      `json:"kind"`
	Detail  string      `json:"detail,omitempty"`
	Payload interface{} `json:"payload,omitempty"`
}

const (
	StatusPending  = "pending_manual_review"
	StatusAccepted = "accepted"
	StatusRejected = "rejected"
	StatusBlocked  = "needs_manual_choice"
)
