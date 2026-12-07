package mocksem

import (
	"sort"
	"unicode"
)

// Tokenize 是无依赖的本地分词：
// 连续字母/数字作为一个词元，每个中文字符同时产出单字词元与
// 相邻两字 bigram，使 Jaccard 相似度可以衡量中文措辞的接近程度。
func Tokenize(text string) []string {
	runes := []rune(text)
	seen := map[string]bool{}
	var han []rune

	flushHan := func() {
		for index, char := range han {
			seen[string(char)] = true
			if index+1 < len(han) {
				seen[string(han[index:index+2])] = true
			}
		}
		han = nil
	}

	for _, char := range runes {
		switch {
		case unicode.Is(unicode.Han, char):
			han = append(han, char)
		case unicode.IsLetter(char) || unicode.IsDigit(char):
			flushHan()
			seen[string(unicode.ToLower(char))] = true
		default:
			flushHan()
		}
	}
	flushHan()

	tokens := make([]string, 0, len(seen))
	for token := range seen {
		tokens = append(tokens, token)
	}
	sort.Strings(tokens)
	return tokens
}

// Similarity 计算两个词元集合的 Jaccard 相似度，取值 [0,1]。
func Similarity(tokensA, tokensB []string) float64 {
	setA := map[string]bool{}
	for _, token := range tokensA {
		setA[token] = true
	}
	setB := map[string]bool{}
	for _, token := range tokensB {
		setB[token] = true
	}
	if len(setA) == 0 || len(setB) == 0 {
		return 0
	}
	intersection := 0
	for token := range setA {
		if setB[token] {
			intersection++
		}
	}
	union := len(setA) + len(setB) - intersection
	return float64(intersection) / float64(union)
}
