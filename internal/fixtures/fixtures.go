// Package fixtures builds the local mock interview audio used by the demo.
//
// Two model versions ("mock-v1" and "mock-v2") hear slightly different token
// sequences. The v1 take deliberately includes oral repetitions and an
// unclear token; v2 cleans some wording but still leaves one low-confidence
// segment so the locking path is exercised.
package fixtures

import (
	"time"

	"evidencechain/internal/domain"
	"evidencechain/internal/transcribe"
)

const (
	// ModelV1 is the baseline mock model.
	ModelV1 = "mock-v1"
	// ModelV2 is the improved mock model used for re-transcription.
	ModelV2 = "mock-v2"
)

// InterviewID is the fixed demo interview identifier.
const InterviewID = "iv-20261208-01"

// Segments returns the demo segments with takes for both model versions.
func Segments(base time.Time) []transcribe.AudioSegment {
	return []transcribe.AudioSegment{
		{
			ID:   "frag-001",
			Span: domain.Span{StartMS: 0, EndMS: 8200},
			Anchor: domain.ChainAnchor{
				Topic: "项目延期原因", Person: "张伟", Time: base,
			},
			Takes: map[string][]string{
				ModelV1: {"我", "我", "觉得", "延期", "主要", "是", "需求", "变更", "太", "频繁"},
				ModelV2: {"我", "觉得", "延期", "主要", "是", "需求", "变更", "比较", "频繁"},
			},
		},
		{
			ID:   "frag-002",
			Span: domain.Span{StartMS: 8200, EndMS: 17300},
			Anchor: domain.ChainAnchor{
				Topic: "项目延期原因", Person: "张伟", Time: base,
			},
			Takes: map[string][]string{
				ModelV1: {"那个", "嗯", "供应商", transcribe.UnclearToken, "交付", "交付", "延迟", "了", "两周"},
				ModelV2: {"供应商", "那边", transcribe.UnclearToken, "物料", "交付", "延迟", "了", "大概", "两周"},
			},
		},
		{
			ID:   "frag-003",
			Span: domain.Span{StartMS: 17300, EndMS: 26000},
			Anchor: domain.ChainAnchor{
				Topic: "责任归属", Person: "李娜", Time: base.Add(2 * time.Hour),
			},
			Takes: map[string][]string{
				ModelV1: {"嗯", "我", "认为", "是", "人手", "不足", "造成", "进度", "落后"},
				ModelV2: {"我", "认为", "是", "人手", "不足", "造成", "进度", "落后"},
			},
		},
		{
			ID:   "frag-004",
			Span: domain.Span{StartMS: 26000, EndMS: 34100},
			Anchor: domain.ChainAnchor{
				Topic: "责任归属", Person: "李娜", Time: base.Add(2 * time.Hour),
			},
			Takes: map[string][]string{
				ModelV1: {"我", "认为", "是", "人手", "不足", "造成", "进度", "落后"},
				ModelV2: {"我", "认为", "是", "人手", "不足", "造成", "整体", "进度", "落后"},
			},
		},
	}
}
