// Package mocksem 提供纯本地的语义标注 mock：
// 规则内置、无网络、无随机，输入相同则输出完全一致。
package mocksem

import (
	"sort"
	"strings"

	"questionclusters/internal/domain"
)

// Rule 是一条内置语义规则。命中 Keyword 后：
// 若任一 ContextToken 出现在问题中，则按对应的上下文概念消歧；
// 否则给出全部候选并标记 Polysemy，交给后续人工/规则拆分。
type Rule struct {
	Keyword      string
	ContextRules []ContextRule
	Fallback     domain.Concept
}

type ContextRule struct {
	ContextTokens []string
	Concept       domain.Concept
}

// Analyzer 持有规则表，可在测试中替换为精简规则。
type Analyzer struct {
	rules []Rule
}

// New 返回带默认规则表的分析器。
func New() *Analyzer {
	return &Analyzer{rules: DefaultRules()}
}

// NewWithRules 用自定义规则构造分析器（测试用）。
func NewWithRules(rules []Rule) *Analyzer {
	return &Analyzer{rules: rules}
}

// Analyze 对单个问题做本地语义标注，返回写入 Concepts 后的副本。
func (a *Analyzer) Analyze(question domain.Question) domain.Question {
	question.Tokens = Tokenize(question.Text)
	question.Concepts = nil

	var concepts []domain.Concept
	for _, rule := range a.rules {
		if !strings.Contains(question.Text, rule.Keyword) {
			continue
		}
		bestContext, bestToken := bestContextMatch(rule, question.Text)
		if bestContext != nil {
			concept := bestContext.Concept
			concept.Source = "mock:" + rule.Keyword
			concept.Context = bestToken
			concepts = append(concepts, concept)
		} else {
			fallback := rule.Fallback
			fallback.Source = "mock:" + rule.Keyword
			fallback.Polysemy = true
			concepts = append(concepts, fallback)
		}
	}

	sort.SliceStable(concepts, func(i, j int) bool {
		return concepts[i].Confidence > concepts[j].Confidence
	})
	question.Concepts = concepts
	return question
}

// AnalyzeAmbiguous 是聚簇阶段使用的标注口径：
// 多义关键词命中时，即便存在上下文证据，也先落到“待消歧”兜底概念，
// 使同一关键词的问题先聚成一个多义簇，再由 SplitPolysemy 显式拆分；
// 同时把可用于消歧的上下文概念作为候选保留在 Concepts 中。
func (a *Analyzer) AnalyzeAmbiguous(question domain.Question) domain.Question {
	question.Tokens = Tokenize(question.Text)
	question.Concepts = nil

	var primary []domain.Concept
	var candidates []domain.Concept
	for _, rule := range a.rules {
		if !strings.Contains(question.Text, rule.Keyword) {
			continue
		}
		bestContext, bestToken := bestContextMatch(rule, question.Text)
		if bestContext == nil {
			fallback := rule.Fallback
			fallback.Source = "mock:" + rule.Keyword
			fallback.Polysemy = true
			primary = append(primary, fallback)
			continue
		}
		fallback := rule.Fallback
		fallback.Source = "mock:" + rule.Keyword
		fallback.Polysemy = true
		primary = append(primary, fallback)

		candidate := bestContext.Concept
		candidate.Source = "mock:" + rule.Keyword
		candidate.Context = bestToken
		candidates = append(candidates, candidate)
	}

	sort.SliceStable(primary, func(i, j int) bool {
		return primary[i].Confidence > primary[j].Confidence
	})
	question.Concepts = append(primary, candidates...)
	return question
}

// AnalyzeAmbiguousAll 批量执行歧义口径标注。
func (a *Analyzer) AnalyzeAmbiguousAll(questions []domain.Question) []domain.Question {
	out := make([]domain.Question, len(questions))
	for index, question := range questions {
		out[index] = a.AnalyzeAmbiguous(question)
	}
	return out
}

// bestContextMatch 在所有命中的上下文词元中选最长者，
// 让更具体的规则（“虚拟内存映射”）优先于泛化词元（“地址”）。
func bestContextMatch(rule Rule, text string) (*ContextRule, string) {
	var best *ContextRule
	bestToken := ""
	for contextIndex := range rule.ContextRules {
		contextRule := &rule.ContextRules[contextIndex]
		for _, contextToken := range contextRule.ContextTokens {
			if strings.Contains(text, contextToken) && len([]rune(contextToken)) > len([]rune(bestToken)) {
				best = contextRule
				bestToken = contextToken
			}
		}
	}
	return best, bestToken
}

// AnalyzeAll 批量标注，保持输入顺序。
func (a *Analyzer) AnalyzeAll(questions []domain.Question) []domain.Question {
	out := make([]domain.Question, len(questions))
	for index, question := range questions {
		out[index] = a.Analyze(question)
	}
	return out
}

// FirstConcept 返回置信度最高的概念名；没有概念时返回空串。
func FirstConcept(question domain.Question) string {
	if len(question.Concepts) == 0 {
		return ""
	}
	return question.Concepts[0].Name
}

// IsPolysemous 判断问题的最高置信概念是否仍是未消歧的多义标注。
func IsPolysemous(question domain.Question) bool {
	return len(question.Concepts) > 0 && question.Concepts[0].Polysemy
}
