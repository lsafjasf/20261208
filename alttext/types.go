// Package alttext 管理课件图像的替代文本：编辑、审计、预览与持久化。
//
// 替代文本与（页面版本, 图像区域, 语言）绑定，换图后旧描述会被显式
// 标记为 stale，而不是继续读给屏幕阅读器用户。
package alttext

import (
	"errors"

	"coursealt/courseware"
)

// 持久化与编辑阶段可能返回的错误。
var (
	// ErrRecordNotFound 没有找到对应区域/语言的替代文本。
	ErrRecordNotFound = errors.New("alttext: record not found")
	// ErrUnknownLanguage 语言不在课件声明的语言集合内。
	ErrUnknownLanguage = errors.New("alttext: language not supported by courseware")
	// ErrCrossPageReuse 同一段替代文本被复用到另一个页面。
	ErrCrossPageReuse = errors.New("alttext: cross-page reuse is not allowed")
	// ErrDecorativeVerbose 装饰图被赋予了冗长说明。
	ErrDecorativeVerbose = errors.New("alttext: decorative image must use empty alt text")
	// ErrFormulaNeedsSpoken 公式截图缺少口头描述。
	ErrFormulaNeedsSpoken = errors.New("alttext: formula screenshot requires a spoken description")
	// ErrChartMismatch 图表替代文本未覆盖可见图表信息。
	ErrChartMismatch = errors.New("alttext: chart alt text does not match visible chart facts")
	// ErrEmptyText 非装饰图的替代文本为空。
	ErrEmptyText = errors.New("alttext: non-decorative image requires non-empty alt text")
)

// AltRecord 是一条替代文本记录。
// 语言、坐标与可访问性状态在此成组保存，并记录编辑时的页面版本，
// 后续审计据此判断记录是否仍属于当前页面版本。
type AltRecord struct {
	PageID      string                         `json:"pageId"`
	RegionID    string                         `json:"regionId"`
	Language    string                         `json:"language"`
	Alt         string                         `json:"alt"`
	Spoken      string                         `json:"spoken,omitempty"`
	PageVersion string                         `json:"pageVersion"`
	ImageRev    string                         `json:"imageRevision"`
	Box         courseware.Box                 `json:"box"`
	Status      courseware.AccessibilityStatus `json:"status"`
	UpdatedAt   string                         `json:"updatedAt"`
}

// GroupKey 是分组存储的复合键：页面 + 区域 + 语言。
type GroupKey struct {
	PageID   string
	RegionID string
	Language string
}

// RegionGroup 是 JSON 中的一个分组：语言、坐标与可访问性状态成组保存。
type RegionGroup struct {
	PageID   string                         `json:"pageId"`
	RegionID string                         `json:"regionId"`
	Language string                         `json:"language"`
	Box      courseware.Box                 `json:"box"`
	Status   courseware.AccessibilityStatus `json:"status"`
	Record   AltRecord                      `json:"record"`
}

// StoreFile 是落盘的主数据文件，每个区域-语言一条分组。
type StoreFile struct {
	CourseID string        `json:"courseId"`
	Groups   []RegionGroup `json:"groups"`
}

// LedgerEntry 记录一次编辑动作，语言与页面版本随编辑一起留痕，
// 便于事后追查描述是在哪个页面版本写入的。
type LedgerEntry struct {
	Action      string `json:"action"`
	PageID      string `json:"pageId"`
	RegionID    string `json:"regionId"`
	Language    string `json:"language"`
	PageVersion string `json:"pageVersion"`
	ImageRev    string `json:"imageRevision"`
	At          string `json:"at"`
}

// Finding 是一条审计发现。
type Finding struct {
	PageID   string                         `json:"pageId"`
	RegionID string                         `json:"regionId"`
	Language string                         `json:"language"`
	Status   courseware.AccessibilityStatus `json:"status"`
	Detail   string                         `json:"detail"`
}

// AuditReport 是一次全量审计的结果。
type AuditReport struct {
	CourseID string    `json:"courseId"`
	At       string    `json:"at"`
	Findings []Finding `json:"findings"`
}

// HasIssues 报告是否存在任何可访问性问题。
func (r *AuditReport) HasIssues() bool { return len(r.Findings) > 0 }

// EditRequest 是一次替代文本编辑的入参。
type EditRequest struct {
	PageID   string
	RegionID string
	Language string
	Alt      string
	// Spoken 仅公式截图需要：对公式读法的口头描述。
	Spoken string
}
