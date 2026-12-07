package feedback

import (
	"sort"
	"strings"
)

// PolysemySense 描述一个多义词的某个义项及其触发线索。
type PolysemySense struct {
	Word  string
	Sense string
	Cues  []string
}

// MockExpander 是多义词展开的本地 mock：不访问网络，只依据预置词表和
// 上下文线索（cue）在本地把多义词展开为确定的义项。
type MockExpander struct {
	senses map[string][]PolysemySense
}

// NewMockExpander 用给定义项表构造展开器；传入 nil 时使用默认词表。
func NewMockExpander(senses []PolysemySense) *MockExpander {
	exp := &MockExpander{senses: make(map[string][]PolysemySense)}
	for _, sense := range senses {
		key := strings.ToLower(sense.Word)
		exp.senses[key] = append(exp.senses[key], sense)
	}
	if len(senses) == 0 {
		for _, sense := range defaultSenses() {
			key := strings.ToLower(sense.Word)
			exp.senses[key] = append(exp.senses[key], sense)
		}
	}
	return exp
}

// Expand 扫描文本中的多义词，按上下文线索选择义项；无线索命中时取首个
// 默认义项，保证结果完全确定、可重复。
func (m *MockExpander) Expand(text string) []string {
	lowered := strings.ToLower(text)
	words := strings.Fields(lowered)
	seen := make(map[string]bool)
	var expanded []string
	for _, word := range words {
		word = strings.Trim(word, ".,!?;:\"'()[]，。！？；：")
		candidates, ok := m.senses[word]
		if !ok {
			continue
		}
		chosen := candidates[0]
		for _, candidate := range candidates[1:] {
			for _, cue := range candidate.Cues {
				if strings.Contains(lowered, strings.ToLower(cue)) {
					chosen = candidate
					break
				}
			}
		}
		term := chosen.Word + "(" + chosen.Sense + ")"
		if !seen[term] {
			seen[term] = true
			expanded = append(expanded, term)
		}
	}
	sort.Strings(expanded)
	return expanded
}

// defaultSenses 提供演示用的本地多义词表。
func defaultSenses() []PolysemySense {
	return []PolysemySense{
		{Word: "bank", Sense: "river_bank", Cues: []string{"river", "water", "shore"}},
		{Word: "bank", Sense: "financial_bank", Cues: []string{"money", "loan", "account", "finance"}},
		{Word: "apple", Sense: "fruit", Cues: []string{"eat", "fruit", "sweet"}},
		{Word: "apple", Sense: "company", Cues: []string{"iphone", "mac", "device", "app"}},
		{Word: "mouse", Sense: "animal", Cues: []string{"cat", "cheese", "field"}},
		{Word: "mouse", Sense: "computer_device", Cues: []string{"click", "cursor", "usb", "computer"}},
	}
}
