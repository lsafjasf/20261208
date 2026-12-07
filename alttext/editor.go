package alttext

import (
	"fmt"
	"strings"
	"time"

	"coursealt/courseware"
)

// Clock 让时间可被测试替换。
type Clock func() time.Time

// Editor 编排“校验 → 成组保存 → 台账留痕”的编辑流程。
type Editor struct {
	store  *Store
	source courseware.Source
	now    Clock
}

// NewEditor 构造编辑器，默认使用 UTC 当前时间。
func NewEditor(store *Store, source courseware.Source) *Editor {
	return &Editor{
		store:  store,
		source: source,
		now:    func() time.Time { return time.Now().UTC() },
	}
}

// WithClock 注入自定义时钟，主要用于确定性测试。
func (e *Editor) WithClock(clock Clock) *Editor {
	e.now = clock
	return e
}

// Edit 写入或更新一条替代文本。页面版本与图像区域共同定位，
// 编辑后记录语言和页面版本，杜绝跨页面复用。
func (e *Editor) Edit(req EditRequest) (*AltRecord, error) {
	course, err := e.source.Load()
	if err != nil {
		return nil, err
	}
	if !supportsLanguage(course, req.Language) {
		return nil, fmt.Errorf("%w: %s", ErrUnknownLanguage, req.Language)
	}
	page, region, err := course.Region(req.PageID, req.RegionID)
	if err != nil {
		return nil, err
	}

	groups, err := e.store.List()
	if err != nil {
		return nil, err
	}

	status, err := validateEdit(req, region, req.Language, groups)
	if err != nil {
		return nil, err
	}

	now := e.now().Format(time.RFC3339)
	record := AltRecord{
		PageID:      page.PageID,
		RegionID:    region.RegionID,
		Language:    req.Language,
		Alt:         strings.TrimSpace(req.Alt),
		Spoken:      strings.TrimSpace(req.Spoken),
		PageVersion: page.Version,
		ImageRev:    region.Revision,
		Box:         region.Box,
		Status:      status,
		UpdatedAt:   now,
	}
	group := RegionGroup{
		PageID:   page.PageID,
		RegionID: region.RegionID,
		Language: req.Language,
		Box:      region.Box,
		Status:   status,
		Record:   record,
	}
	entry := LedgerEntry{
		Action:      "edit",
		PageID:      page.PageID,
		RegionID:    region.RegionID,
		Language:    req.Language,
		PageVersion: page.Version,
		ImageRev:    region.Revision,
		At:          now,
	}
	if err := e.store.Save(course.CourseID, group, entry); err != nil {
		return nil, err
	}
	return &record, nil
}

// MarkDecorative 把装饰图登记为空替代文本；任何冗长说明都会被拒绝。
func (e *Editor) MarkDecorative(pageID, regionID, language string) (*AltRecord, error) {
	return e.Edit(EditRequest{
		PageID:   pageID,
		RegionID: regionID,
		Language: language,
	})
}

func supportsLanguage(course *courseware.Courseware, language string) bool {
	for _, candidate := range course.Languages {
		if candidate == language {
			return true
		}
	}
	return false
}
