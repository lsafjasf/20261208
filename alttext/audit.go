package alttext

import (
	"fmt"
	"strings"
	"time"

	"coursealt/courseware"
)

// Audit 对照课件当前快照审计全部页面、区域与语言：
// 换图后页面版本/图像修订号对不上的记录一律标记为 stale，
// 同时检查缺项、装饰图冗长、公式口头描述、图表一致性与跨页复用。
func (e *Editor) Audit() (*AuditReport, error) {
	course, err := e.source.Load()
	if err != nil {
		return nil, err
	}
	groups, err := e.store.List()
	if err != nil {
		return nil, err
	}

	index := make(map[GroupKey]*RegionGroup, len(groups))
	for i := range groups {
		index[groupKey(groups[i])] = &groups[i]
		groups[i].Status = courseware.StatusOK
		groups[i].Record.Status = courseware.StatusOK
	}

	report := &AuditReport{
		CourseID: course.CourseID,
		At:       e.now().Format(time.RFC3339),
		Findings: []Finding{},
	}

	for _, page := range course.Pages {
		for _, region := range page.Regions {
			for _, language := range course.Languages {
				key := GroupKey{PageID: page.PageID, RegionID: region.RegionID, Language: language}
				group := index[key]
				if group == nil {
					report.Findings = append(report.Findings, Finding{
						PageID: page.PageID, RegionID: region.RegionID, Language: language,
						Status: courseware.StatusMissing,
						Detail: "缺少替代文本",
					})
					continue
				}
				e.auditGroup(&page, &region, language, group, report)
			}
		}
	}

	e.auditReuse(groups, report)

	if err := e.store.ReplaceAll(course.CourseID, groups); err != nil {
		return nil, err
	}
	if _, err := e.store.SaveReport(*report); err != nil {
		return nil, err
	}
	return report, nil
}

func (e *Editor) auditGroup(page *courseware.Page, region *courseware.ImageRegion, language string, group *RegionGroup, report *AuditReport) {
	finding := func(status courseware.AccessibilityStatus, detail string) {
		group.Status = status
		group.Record.Status = status
		report.Findings = append(report.Findings, Finding{
			PageID: page.PageID, RegionID: region.RegionID, Language: language,
			Status: status, Detail: detail,
		})
	}

	if group.Record.PageVersion != page.Version || group.Record.ImageRev != region.Revision {
		finding(courseware.StatusStale, fmt.Sprintf(
			"图像已换版（页面 %s，修订 %s），替代文本仍对应旧版本 %s/%s",
			page.Version, region.Revision, group.Record.PageVersion, group.Record.ImageRev))
		return
	}
	if group.Box != region.Box {
		finding(courseware.StatusStale, "图像区域坐标已变化，替代文本需要重新定位")
		return
	}

	alt := strings.TrimSpace(group.Record.Alt)
	switch region.Kind {
	case courseware.KindDecorative:
		if isDecorativeVerbose(alt) {
			finding(courseware.StatusDecorativeVerbose, "装饰图不应携带冗长说明，应使用空替代文本")
		}
	case courseware.KindFormula:
		if alt == "" {
			finding(courseware.StatusMissing, "公式截图缺少替代文本")
		} else if strings.TrimSpace(group.Record.Spoken) == "" {
			finding(courseware.StatusFormulaNoSpoken, "公式截图缺少口头描述（读法说明）")
		}
	case courseware.KindChart:
		if alt == "" {
			finding(courseware.StatusMissing, "图表截图缺少替代文本")
			break
		}
		if ok, missing := chartCoversFacts(alt, region.Facts, language); !ok {
			finding(courseware.StatusChartMismatch, "替代文本未覆盖可见图表信息："+strings.Join(missing, "；"))
		}
	default:
		if alt == "" {
			finding(courseware.StatusMissing, "图像缺少替代文本")
		}
	}
}

// auditReuse 全局扫描同语言下完全相同的 alt 是否出现在不同页面。
func (e *Editor) auditReuse(groups []RegionGroup, report *AuditReport) {
	type first struct {
		pageID string
		key    GroupKey
	}
	seen := make(map[string]first)
	for i := range groups {
		g := &groups[i]
		needle := g.Language + "|" + normalizedFold(g.Record.Alt)
		if normalizedFold(g.Record.Alt) == "" {
			continue
		}
		prev, ok := seen[needle]
		if !ok {
			seen[needle] = first{pageID: g.PageID, key: groupKey(*g)}
			continue
		}
		if prev.pageID != g.PageID {
			g.Status = courseware.StatusReused
			g.Record.Status = courseware.StatusReused
			report.Findings = append(report.Findings, Finding{
				PageID: g.PageID, RegionID: g.RegionID, Language: g.Language,
				Status: courseware.StatusReused,
				Detail: fmt.Sprintf("替代文本与页面 %s 的区域 %s 重复，疑似跨页面复用", prev.pageID, prev.key.RegionID),
			})
		}
	}
}

func groupKey(g RegionGroup) GroupKey {
	return GroupKey{PageID: g.PageID, RegionID: g.RegionID, Language: g.Language}
}
