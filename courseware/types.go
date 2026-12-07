// Package courseware 定义课件页面、图像区域与本地 mock 数据源。
//
// 图表和公式截图由本地 mock 切入课件：Source 抽象屏蔽了真实 CMS，
// MockSource 在内存中维护页面版本与图像区域，供 alt 编辑与预览使用。
package courseware

import "errors"

// ImageKind 描述图像区域承载的内容类型。
type ImageKind string

const (
	// KindChart 图表截图：替代文本必须与可见图表信息一致。
	KindChart ImageKind = "chart"
	// KindFormula 公式截图：替代文本之外还需口头描述（spoken description）。
	KindFormula ImageKind = "formula"
	// KindDecorative 装饰图：不生成冗长说明，使用空替代文本即可。
	KindDecorative ImageKind = "decorative"
	// KindIllustration 一般插图：给出简明描述即可。
	KindIllustration ImageKind = "illustration"
)

// AccessibilityStatus 是图像区域当前的可访问性状态。
// 语言、坐标与可访问性状态在 JSON 文件中成组保存。
type AccessibilityStatus string

const (
	// StatusOK 替代文本存在且与当前图像版本匹配。
	StatusOK AccessibilityStatus = "ok"
	// StatusMissing 缺少替代文本。
	StatusMissing AccessibilityStatus = "missing"
	// StatusStale 图像已换版但替代文本仍描述旧图。
	StatusStale AccessibilityStatus = "stale"
	// StatusDecorativeVerbose 装饰图被赋予了冗长说明。
	StatusDecorativeVerbose AccessibilityStatus = "decorative_verbose"
	// StatusFormulaNoSpoken 公式截图缺少口头描述。
	StatusFormulaNoSpoken AccessibilityStatus = "formula_no_spoken"
	// StatusChartMismatch 图表替代文本与可见图表信息不一致。
	StatusChartMismatch AccessibilityStatus = "chart_mismatch"
	// StatusReused 替代文本疑似跨页面复用。
	StatusReused AccessibilityStatus = "reused"
)

// ErrNotFound 表示页面或图像区域不存在。
var ErrNotFound = errors.New("courseware: page or region not found")

// Box 是图像区域在页面上的定位框，页面版本与图像区域共同定位。
type Box struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// ChartFacts 是图表截图上肉眼可见的关键信息，替代文本必须覆盖这些信息。
type ChartFacts struct {
	ChartType string   `json:"chartType"`
	Title     string   `json:"title"`
	Unit      string   `json:"unit,omitempty"`
	Series    []string `json:"series,omitempty"`
	// Highlight 是图中需要口头点出的关键结论（如峰值、最高类别）。
	Highlight string `json:"highlight,omitempty"`
}

// FormulaInfo 描述公式截图的可见内容。
type FormulaInfo struct {
	// Latex 是公式的结构化表达，仅用于校验，替代文本面向读屏用户另外编写。
	Latex string `json:"latex"`
}

// ImageRegion 是页面上的一个图像区域。换图时 RegionID 与 Box 保持稳定，
// 只有 Revision 与可见内容（Facts/Formula/...）变化，以便识别“旧图描述”。
type ImageRegion struct {
	RegionID string       `json:"regionId"`
	Kind     ImageKind    `json:"kind"`
	Box      Box          `json:"box"`
	Revision string       `json:"revision"`
	Summary  string       `json:"summary,omitempty"`
	Facts    *ChartFacts  `json:"facts,omitempty"`
	Formula  *FormulaInfo `json:"formula,omitempty"`
}

// Page 是课件的一页。图像换版时 Version 递增，替代文本按页面版本记录，
// 避免把旧版本的描述带到新版本或其他页面。
type Page struct {
	PageID  string        `json:"pageId"`
	Version string        `json:"version"`
	Title   string        `json:"title"`
	Regions []ImageRegion `json:"regions"`
}

// Courseware 是一份课件的当前快照。
type Courseware struct {
	CourseID string `json:"courseId"`
	Title    string `json:"title"`
	// Languages 是课件要求替代文本覆盖的语言集合。
	Languages []string `json:"languages"`
	Pages     []Page   `json:"pages"`
}

// Region 按页面 ID 与区域 ID 共同定位图像区域。
func (c *Courseware) Region(pageID, regionID string) (*Page, *ImageRegion, error) {
	for i := range c.Pages {
		page := &c.Pages[i]
		if page.PageID != pageID {
			continue
		}
		for j := range page.Regions {
			region := &page.Regions[j]
			if region.RegionID == regionID {
				return page, region, nil
			}
		}
		return nil, nil, ErrNotFound
	}
	return nil, nil, ErrNotFound
}

// Source 是课件数据源接口，本地 mock 与真实 CMS 实现同一接口。
type Source interface {
	// Load 返回课件当前快照（含页面版本与图像区域）。
	Load() (*Courseware, error)
}
