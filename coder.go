package feedback

import (
	"sort"
	"strings"
)

// Coder 依据版本化编码表对答卷文本做主题与情绪编码。
// 每个版本一张独立词表，升级模型只会让新编码使用新版本，历史编码原样保留。
type Coder struct {
	tables map[string]coderTable
}

type coderTable struct {
	topicKeywords map[string][]string
}

// NewCoder 构造内置 v1、v2 两张编码表的编码器。
func NewCoder() *Coder {
	return &Coder{tables: map[string]coderTable{
		"v1": {topicKeywords: map[string][]string{
			"delivery":  {"delivery", "shipping", "arrive", "late"},
			"quality":   {"quality", "broken", "defect", "durable"},
			"service":   {"service", "support", "staff", "reply"},
			"price":     {"price", "expensive", "cheap", "discount"},
			"packaging": {"packaging", "box", "wrap", "package"},
		}},
		"v2": {topicKeywords: map[string][]string{
			// v2 细化了物流主题，并新增体验主题；v1 旧编码不受影响。
			"logistics":  {"delivery", "shipping", "arrive", "late", "courier", "tracking"},
			"quality":    {"quality", "broken", "defect", "durable"},
			"service":    {"service", "support", "staff", "reply", "attitude"},
			"price":      {"price", "expensive", "cheap", "discount", "value"},
			"packaging":  {"packaging", "box", "wrap", "package"},
			"experience": {"experience", "easy", "smooth", "frustrating", "confusing"},
		}},
	}}
}

// Versions 返回所有支持的编码表版本（排序后）。
func (c *Coder) Versions() []string {
	versions := make([]string, 0, len(c.tables))
	for version := range c.tables {
		versions = append(versions, version)
	}
	sort.Strings(versions)
	return versions
}

// HasVersion 判断编码表版本是否存在。
func (c *Coder) HasVersion(version string) bool {
	_, ok := c.tables[version]
	return ok
}

// Code 在指定版本编码表下产出主题与情绪。未命中任何关键词时归入 other。
func (c *Coder) Code(version, text string) (topic, sentiment string, err error) {
	table, ok := c.tables[version]
	if !ok {
		return "", "", ErrUnknownVersion
	}
	lowered := strings.ToLower(text)
	topic = "other"
	bestHits := 0
	topicNames := make([]string, 0, len(table.topicKeywords))
	for name := range table.topicKeywords {
		topicNames = append(topicNames, name)
	}
	sort.Strings(topicNames)
	for _, name := range topicNames {
		hits := 0
		for _, keyword := range table.topicKeywords[name] {
			if strings.Contains(lowered, keyword) {
				hits++
			}
		}
		if hits > bestHits {
			bestHits = hits
			topic = name
		}
	}
	sentiment = classifySentiment(lowered)
	return topic, sentiment, nil
}

// classifySentiment 是本地确定性情绪规则：负面线索优先，其次正面，否则中性。
func classifySentiment(lowered string) string {
	negative := []string{"bad", "angry", "broken", "late", "terrible", "awful",
		"frustrating", "confusing", "defect", "expensive", "hate", "poor"}
	positive := []string{"good", "great", "love", "happy", "smooth", "easy",
		"durable", "cheap", "excellent", "nice"}
	for _, word := range negative {
		if strings.Contains(lowered, word) {
			return "negative"
		}
	}
	for _, word := range positive {
		if strings.Contains(lowered, word) {
			return "positive"
		}
	}
	return "neutral"
}
