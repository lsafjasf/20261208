package alttext

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"coursealt/courseware"
)

// PreviewRow 是预览中一个“页面 × 区域 × 语言”的行。
type PreviewRow struct {
	PageID      string                         `json:"pageId"`
	PageTitle   string                         `json:"pageTitle"`
	PageVersion string                         `json:"pageVersion"`
	RegionID    string                         `json:"regionId"`
	Kind        courseware.ImageKind           `json:"kind"`
	Language    string                         `json:"language"`
	Box         courseware.Box                 `json:"box"`
	Alt         string                         `json:"alt"`
	Spoken      string                         `json:"spoken,omitempty"`
	Status      courseware.AccessibilityStatus `json:"status"`
}

// PreviewReport 是屏幕阅读器视角的整份课件预览。
type PreviewReport struct {
	CourseID string       `json:"courseId"`
	Title    string       `json:"title"`
	Rows     []PreviewRow `json:"rows"`
}

var localizedLabels = map[string]map[string]string{
	"zh-CN": {
		"title":   "替代文本预览",
		"page":    "页面",
		"region":  "区域",
		"kind":    "类型",
		"lang":    "语言",
		"box":     "坐标",
		"status":  "状态",
		"alt":     "替代文本",
		"spoken":  "口头描述",
		"missing": "（缺失）",
		"stale":   "（描述旧图，待更新）",
	},
	"en": {
		"title":   "Alt Text Preview",
		"page":    "Page",
		"region":  "Region",
		"kind":    "Kind",
		"lang":    "Lang",
		"box":     "Box",
		"status":  "Status",
		"alt":     "Alt",
		"spoken":  "Spoken",
		"missing": "(missing)",
		"stale":   "(describes old image, needs update)",
	},
}

var statusLabels = map[string]map[courseware.AccessibilityStatus]string{
	"zh-CN": {
		courseware.StatusOK:                "正常",
		courseware.StatusMissing:           "缺失",
		courseware.StatusStale:             "旧图描述",
		courseware.StatusDecorativeVerbose: "装饰图冗长",
		courseware.StatusFormulaNoSpoken:   "公式缺口头描述",
		courseware.StatusChartMismatch:     "图表信息不一致",
		courseware.StatusReused:            "跨页面复用",
	},
	"en": {
		courseware.StatusOK:                "ok",
		courseware.StatusMissing:           "missing",
		courseware.StatusStale:             "stale",
		courseware.StatusDecorativeVerbose: "verbose decorative",
		courseware.StatusFormulaNoSpoken:   "formula missing spoken",
		courseware.StatusChartMismatch:     "chart mismatch",
		courseware.StatusReused:            "reused across pages",
	},
}

// BuildPreview 汇总课件快照与已存分组，缺失语言以 missing 行显式展示。
func (e *Editor) BuildPreview() (*PreviewReport, error) {
	course, err := e.source.Load()
	if err != nil {
		return nil, err
	}
	groups, err := e.store.List()
	if err != nil {
		return nil, err
	}
	index := make(map[GroupKey]RegionGroup, len(groups))
	for _, g := range groups {
		index[groupKey(g)] = g
	}

	report := &PreviewReport{CourseID: course.CourseID, Title: course.Title, Rows: []PreviewRow{}}
	for _, page := range course.Pages {
		for _, region := range page.Regions {
			for _, language := range course.Languages {
				key := GroupKey{PageID: page.PageID, RegionID: region.RegionID, Language: language}
				row := PreviewRow{
					PageID: page.PageID, PageTitle: page.Title, PageVersion: page.Version,
					RegionID: region.RegionID, Kind: region.Kind, Language: language,
					Box: region.Box, Status: courseware.StatusMissing,
				}
				if g, ok := index[key]; ok {
					row.Alt = g.Record.Alt
					row.Spoken = g.Record.Spoken
					row.Status = g.Status
					if g.Record.PageVersion != page.Version || g.Record.ImageRev != region.Revision {
						row.Status = courseware.StatusStale
					}
				}
				report.Rows = append(report.Rows, row)
			}
		}
	}
	return report, nil
}

// RenderText 把预览写成对齐的纯文本表格，语言不同时各自加小节。
func (r *PreviewReport) RenderText(w io.Writer) error {
	labels := localizedLabels["zh-CN"]
	fmt.Fprintf(w, "%s：%s（%s）\n\n", labels["title"], r.Title, r.CourseID)

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
		labels["page"], labels["region"], labels["kind"], labels["lang"],
		labels["box"], labels["status"], labels["alt"])

	currentLang := ""
	for _, row := range r.Rows {
		if currentLang != "" && currentLang != row.Language {
			fmt.Fprintln(tw)
		}
		currentLang = row.Language
		alt := row.Alt
		if alt == "" && row.Kind != courseware.KindDecorative {
			alt = localizedLabels[row.Language]["missing"]
		}
		if row.Status == courseware.StatusStale {
			alt = alt + " " + localizedLabels[row.Language]["stale"]
		}
		fmt.Fprintf(tw, "%s/%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			row.PageID, row.PageVersion, row.RegionID, row.Kind, row.Language,
			formatBox(row.Box), statusLabels[row.Language][row.Status],
			truncate(alt, 60))
		if strings.TrimSpace(row.Spoken) != "" {
			fmt.Fprintf(tw, "  └ %s: %s\n", localizedLabels[row.Language]["spoken"], truncate(row.Spoken, 60))
		}
	}
	return tw.Flush()
}

func formatBox(box courseware.Box) string {
	return fmt.Sprintf("(%.0f,%.0f %.0fx%.0f)", box.X, box.Y, box.Width, box.Height)
}

func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return strings.TrimSpace(string(runes[:limit])) + "…"
}
