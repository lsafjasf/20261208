// Package report 汇总校验结论并输出可追溯 JSON：
// 专业过滤结果与修订坐标在同一文件中并列，每条结论附代码定位与来源。
package report

import (
	"drawingqa/internal/model"
	"drawingqa/internal/verify"
)

// FilterRow 是一次专业×修订交叉过滤的追溯行。
type FilterRow struct {
	ProjectID  string               `json:"projectId"`
	Discipline string               `json:"discipline"`
	DrawingNo  string               `json:"drawingNo"`
	Revision   string               `json:"revision"`
	Accepted   []model.Annotation   `json:"accepted"`
	Rejected   []verify.RejectedHit `json:"rejected"`
}

// TraceRow 并列展示旧坐标与现行修订坐标的修订追溯。
type TraceRow struct {
	QAID            string             `json:"qaId"`
	Discipline      string             `json:"discipline"`
	DrawingNo       string             `json:"drawingNo"`
	CitedRevision   string             `json:"citedRevision"`
	CurrentRevision string             `json:"currentRevision"`
	CitedCoord      model.Coordinate   `json:"citedCoord"`
	CurrentCoord    *model.Coordinate  `json:"currentCoord,omitempty"`
	SimilarText     []model.Annotation `json:"similarText,omitempty"`
	Status          string             `json:"status"`
	Source          string             `json:"source"`
}

// Summary 是按状态统计的摘要。
type Summary struct {
	Total   int `json:"total"`
	Valid   int `json:"valid"`
	Stale   int `json:"stale"`
	Invalid int `json:"invalid"`
}

// Report 是完整的追溯报告。
type Report struct {
	GeneratedAt       string             `json:"generatedAt"`
	Toolchain         string             `json:"toolchain"`
	Project           model.Project      `json:"project"`
	Summary           Summary            `json:"summary"`
	DisciplineFilters []FilterRow        `json:"disciplineFilters"`
	CoordTrace        []TraceRow         `json:"coordRevisionTrace"`
	QAVerdicts        []verify.QAVerdict `json:"qaVerdicts"`
	TraceLog          []verify.Event     `json:"traceLog"`
}

// Builder 收集过滤查询、判定与事件。
type Builder struct {
	filters  []FilterRow
	verifier *verify.Verifier
}

func NewBuilder(verifier *verify.Verifier) *Builder {
	return &Builder{verifier: verifier, filters: []FilterRow{}}
}

// AddFilter 记录一次交叉过滤查询的结果。
func (b *Builder) AddFilter(q verify.QueryResult) {
	b.filters = append(b.filters, FilterRow{
		ProjectID:  q.ProjectID,
		Discipline: q.Discipline,
		DrawingNo:  q.DrawingNo,
		Revision:   q.Revision,
		Accepted:   q.Accepted,
		Rejected:   q.Rejected,
	})
}
