package alttext

import (
	"strings"
	"unicode/utf8"

	"coursealt/courseware"
)

// decorativeLimit 是装饰图允许的替代文本长度上限；装饰图应使用空 alt。
const decorativeLimit = 0

// factAliases 把 mock 中以中文保存的图表事实映射到各语言的可匹配说法。
// 真实系统里这些别名可由内容管理侧维护；mock 场景内置最小集合即可。
var factAliases = map[string]map[string][]string{
	"en": {
		"图":               {"chart"},
		"2026 Q3 产品线销售额":  {"2026 Q3 product line sales"},
		"万元":              {"10k CNY", "10,000 CNY", "ten thousand CNY"},
		"笔记本":             {"Laptop"},
		"平板":              {"Tablet"},
		"手表":              {"Watch"},
		"耳机":              {"Headphone"},
		"笔记本 820 万元最高":    {"Laptop is highest at 8.2 million", "820"},
		"2026 Q4 产品线销售额":  {"2026 Q4 product line sales"},
		"耳机 960 万元最高":     {"Headphone", "960"},
		"近 6 个月日活用户":      {"daily active users"},
		"万人":              {"10k users", "ten thousand users"},
		"日活":              {"daily active", "DAU"},
		"11 月达到 410 万人峰值": {"peak", "4.1 million", "410"},
	},
}

// chartTypeWords 按语言与图表类型给出替代文本应包含的类型词。
var chartTypeWords = map[string]map[string]string{
	"zh-CN": {"bar": "柱状图", "line": "折线图", "pie": "饼图"},
	"en":    {"bar": "bar chart", "line": "line chart", "pie": "pie chart"},
}

// normalizedFold 去除空白并转小写，便于中英文做包含判断。
func normalizedFold(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), ""))
}

// containsFold 判断 text 是否包含 token（忽略大小写与空白差异）。
func containsFold(text, token string) bool {
	if token == "" {
		return true
	}
	return strings.Contains(normalizedFold(text), normalizedFold(token))
}

// factAccepted 判断某语言下，事实词 token 是否被 alt 覆盖
// （英文等语言走别名表，中文直接匹配原词）。
func factAccepted(language, token, alt string) bool {
	if containsFold(alt, token) {
		return true
	}
	aliases, ok := factAliases[language][token]
	if !ok {
		return false
	}
	for _, alias := range aliases {
		if containsFold(alt, alias) {
			return true
		}
	}
	return false
}

// isDecorativeVerbose 装饰图不应有冗长说明，任何非空 alt 都判定为冗长。
func isDecorativeVerbose(alt string) bool {
	return utf8.RuneCountInString(strings.TrimSpace(alt)) > decorativeLimit
}

// chartCoversFacts 校验图表替代文本与可见图表信息一致：
// 图表类型、标题、单位、系列名称与关键结论都应在 alt 中出现。
func chartCoversFacts(alt string, facts *courseware.ChartFacts, language string) (bool, []string) {
	missing := make([]string, 0, 6)
	if facts == nil {
		return true, missing
	}
	if words, ok := chartTypeWords[language]; ok {
		if vocab, ok := words[facts.ChartType]; ok && !containsFold(alt, vocab) {
			missing = append(missing, "图表类型:"+vocab)
		}
	}
	if facts.Title != "" && !factAccepted(language, facts.Title, alt) {
		missing = append(missing, "标题:"+facts.Title)
	}
	if facts.Unit != "" && !factAccepted(language, facts.Unit, alt) {
		missing = append(missing, "单位:"+facts.Unit)
	}
	for _, series := range facts.Series {
		if !factAccepted(language, series, alt) {
			missing = append(missing, "系列:"+series)
		}
	}
	if facts.Highlight != "" && !factAccepted(language, facts.Highlight, alt) {
		missing = append(missing, "关键结论:"+facts.Highlight)
	}
	return len(missing) == 0, missing
}

// reusedOnOtherPage 在已有分组里查找同样的 alt 文本是否已用于其他页面。
// 同一页面内不同区域允许相同措辞；跨页面复用会让读屏用户混淆上下文。
func reusedOnOtherPage(groups []RegionGroup, pageID, regionID, language, alt string) *RegionGroup {
	needle := normalizedFold(alt)
	if needle == "" {
		return nil
	}
	for i := range groups {
		g := &groups[i]
		if g.Language != language || g.PageID == pageID {
			continue
		}
		if normalizedFold(g.Record.Alt) == needle {
			return g
		}
	}
	return nil
}

// validateEdit 在写入前做全部规则校验，返回带状态的错误与审计状态。
func validateEdit(req EditRequest, region *courseware.ImageRegion, language string, groups []RegionGroup) (courseware.AccessibilityStatus, error) {
	alt := strings.TrimSpace(req.Alt)

	if region.Kind == courseware.KindDecorative {
		if isDecorativeVerbose(alt) {
			return courseware.StatusDecorativeVerbose, ErrDecorativeVerbose
		}
		return courseware.StatusOK, nil
	}

	if alt == "" {
		return courseware.StatusMissing, ErrEmptyText
	}

	if region.Kind == courseware.KindFormula && strings.TrimSpace(req.Spoken) == "" {
		return courseware.StatusFormulaNoSpoken, ErrFormulaNeedsSpoken
	}

	// 跨页面复用优先判定：同一段话出现在别的页面，无论图表事实是否碰巧
	// 匹配，都会让读屏用户误判上下文，必须先拦下。
	if reused := reusedOnOtherPage(groups, req.PageID, req.RegionID, language, alt); reused != nil {
		return courseware.StatusReused, ErrCrossPageReuse
	}

	if region.Kind == courseware.KindChart {
		ok, _ := chartCoversFacts(alt, region.Facts, language)
		if !ok {
			return courseware.StatusChartMismatch, ErrChartMismatch
		}
	}

	return courseware.StatusOK, nil
}
