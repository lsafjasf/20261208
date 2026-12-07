// Package similar 提供本地、确定性的相近措辞检测。
// 结果仅用于标注和人工复核，绝不会自动合并发言或改写已锁定结论。
package similar

import (
	"sort"
	"strings"
	"unicode"
)

// DefaultThreshold 是默认相似门限。它刻意保守，避免把普通同主题发言
// 误判成对既有结论的确认。
const DefaultThreshold = 0.5

// Score 返回两个文本的近似度，范围为 0..1。
func Score(a, b string) float64 {
	na, nb := normalize(a), normalize(b)
	if na == "" || nb == "" {
		return 0
	}
	if na == nb {
		return 1
	}
	if strings.Contains(na, nb) || strings.Contains(nb, na) {
		if float64(minRunes(na, nb))/float64(maxRunes(na, nb)) >= 0.6 {
			return 0.9
		}
	}

	ta, tb := tokens(na), tokens(nb)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	common := 0
	for token, countA := range ta {
		if countB, ok := tb[token]; ok {
			if countA < countB {
				common += countA
			} else {
				common += countB
			}
		}
	}
	return 2 * float64(common) / float64(lenTokens(ta)+lenTokens(tb))
}

// Match 描述一段文本与既有目标之间的近似关系。
type Match struct {
	TargetID string  `json:"targetId"`
	Score    float64 `json:"score"`
}

// Candidate 是参与近似比较的目标。
type Candidate struct {
	ID   string
	Text string
}

// Find 返回达到门限的候选，按分数降序、ID 升序排列，保证结果稳定。
func Find(text string, candidates []Candidate, threshold float64) []Match {
	if threshold <= 0 {
		threshold = DefaultThreshold
	}
	matches := make([]Match, 0, len(candidates))
	for _, candidate := range candidates {
		score := Score(text, candidate.Text)
		if score >= threshold {
			matches = append(matches, Match{TargetID: candidate.ID, Score: score})
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].Score == matches[j].Score {
			return matches[i].TargetID < matches[j].TargetID
		}
		return matches[i].Score > matches[j].Score
	})
	return matches
}

func normalize(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case unicode.IsSpace(r), unicode.IsPunct(r), unicode.IsSymbol(r):
			continue
		case r >= '０' && r <= '９':
			b.WriteRune(r - '０' + '0')
		case r >= 'Ａ' && r <= 'Ｚ':
			b.WriteRune(r - 'Ａ' + 'a')
		case r >= 'ａ' && r <= 'ｚ':
			b.WriteRune(r - 'ａ' + 'a')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func tokens(text string) map[string]int {
	runes := []rune(text)
	result := map[string]int{}
	asciiWord := strings.Builder{}
	flushASCII := func() {
		if asciiWord.Len() > 0 {
			result[asciiWord.String()]++
			asciiWord.Reset()
		}
	}
	for index, r := range runes {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			asciiWord.WriteRune(r)
			continue
		}
		flushASCII()
		if unicode.Is(unicode.Han, r) {
			result[string(r)]++
			if index+1 < len(runes) && unicode.Is(unicode.Han, runes[index+1]) {
				result[string(runes[index:index+2])]++
			}
		}
	}
	flushASCII()
	return result
}

func lenTokens(tokens map[string]int) int {
	total := 0
	for _, count := range tokens {
		total += count
	}
	return total
}

func minRunes(a, b string) int {
	if len([]rune(a)) < len([]rune(b)) {
		return len([]rune(a))
	}
	return len([]rune(b))
}

func maxRunes(a, b string) int {
	if len([]rune(a)) > len([]rune(b)) {
		return len([]rune(a))
	}
	return len([]rune(b))
}
