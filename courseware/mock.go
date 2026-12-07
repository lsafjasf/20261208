package courseware

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// MockSource 是纯内存的本地 mock，模拟“图表和公式截图切入课件”。
// 无需任何外部服务即可复现换图、版本递增与区域共同定位。
type MockSource struct {
	course *Courseware
}

// NewMockSource 构造一份带代表性场景的课件：
// 柱状图、折线图、公式截图、装饰图与普通插图，覆盖中英双语。
func NewMockSource() *MockSource {
	course := &Courseware{
		CourseID:  "C-ALPHA-101",
		Title:     "数据可视化入门",
		Languages: []string{"zh-CN", "en"},
		Pages: []Page{
			{
				PageID:  "p-01",
				Version: "v3",
				Title:   "第一页：季度销售柱状图",
				Regions: []ImageRegion{
					{
						RegionID: "r-bar",
						Kind:     KindChart,
						Box:      Box{X: 40, Y: 120, Width: 480, Height: 320},
						Summary:  "2026 年三季度各产品线销售额柱状图",
						Facts: &ChartFacts{
							ChartType: "bar",
							Title:     "2026 Q3 产品线销售额",
							Unit:      "万元",
							Series:    []string{"笔记本", "平板", "手表"},
							Highlight: "笔记本 820 万元最高",
						},
					},
					{
						RegionID: "r-formula",
						Kind:     KindFormula,
						Box:      Box{X: 60, Y: 470, Width: 260, Height: 80},
						Summary:  "环比增长率公式截图",
						Formula:  &FormulaInfo{Latex: `g = (V_t - V_{t-1}) / V_{t-1} \times 100\%`},
					},
				},
			},
			{
				PageID:  "p-02",
				Version: "v2",
				Title:   "第二页：活跃趋势与装饰元素",
				Regions: []ImageRegion{
					{
						RegionID: "r-line",
						Kind:     KindChart,
						Box:      Box{X: 40, Y: 110, Width: 520, Height: 300},
						Summary:  "近六个月日活用户折线图",
						Facts: &ChartFacts{
							ChartType: "line",
							Title:     "近 6 个月日活用户",
							Unit:      "万人",
							Series:    []string{"日活"},
							Highlight: "11 月达到 410 万人峰值",
						},
					},
					{
						RegionID: "r-ornament",
						Kind:     KindDecorative,
						Box:      Box{X: 600, Y: 40, Width: 90, Height: 90},
						Summary:  "页角波浪分隔纹样",
					},
					{
						RegionID: "r-illust",
						Kind:     KindIllustration,
						Box:      Box{X: 600, Y: 300, Width: 120, Height: 120},
						Summary:  "讲师讲解插图",
					},
				},
			},
		},
	}
	for i := range course.Pages {
		for j := range course.Pages[i].Regions {
			region := &course.Pages[i].Regions[j]
			region.Revision = regionRevision(region)
		}
	}
	return &MockSource{course: course}
}

// Load 返回课件快照的深拷贝，调用方的修改不会污染 mock 内部状态。
func (m *MockSource) Load() (*Courseware, error) {
	raw, err := json.Marshal(m.course)
	if err != nil {
		return nil, err
	}
	var clone Courseware
	if err := json.Unmarshal(raw, &clone); err != nil {
		return nil, err
	}
	return &clone, nil
}

// MutateImage 在保持区域 ID、坐标与类型不变的前提下替换截图内容，
// 模拟“课件图片换了一版”的真实场景，并返回换页后的页面版本。
func (m *MockSource) MutateImage(pageID, regionID, summary string, facts *ChartFacts, formula *FormulaInfo) (string, error) {
	page, region, err := m.course.Region(pageID, regionID)
	if err != nil {
		return "", err
	}
	region.Summary = summary
	region.Facts = facts
	region.Formula = formula
	region.Revision = regionRevision(region)
	page.Version = bumpVersion(page.Version)
	return page.Version, nil
}

// bumpVersion 把 v3 形式的页面版本递增为 v4；非标准形式回退为加后缀。
func bumpVersion(version string) string {
	if len(version) > 1 && version[0] == 'v' {
		n := 0
		ok := true
		for _, r := range version[1:] {
			if r < '0' || r > '9' {
				ok = false
				break
			}
			n = n*10 + int(r-'0')
		}
		if ok {
			return "v" + itoa(n+1)
		}
	}
	return version + "-r1"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// regionRevision 对区域可见内容做确定性哈希，内容变化必然产生新修订号，
// 坐标与区域 ID 不参与哈希，保证“同区域换图”可被识别。
func regionRevision(region *ImageRegion) string {
	payload := struct {
		Kind    ImageKind    `json:"kind"`
		Summary string       `json:"summary,omitempty"`
		Facts   *ChartFacts  `json:"facts,omitempty"`
		Formula *FormulaInfo `json:"formula,omitempty"`
	}{
		Kind:    region.Kind,
		Summary: region.Summary,
		Facts:   region.Facts,
		Formula: region.Formula,
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return "rev-" + hex.EncodeToString(sum[:8])
}
