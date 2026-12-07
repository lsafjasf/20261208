// Package cluster 实现按课程、章节、语义的确定性聚簇。
// 课程与章节是硬边界：跨课程、跨章节的问题不会进入同一簇，
// 语义（mock 概念 + 阈值内措辞相似度）只在同一 (课程,章节) 内起作用。
package cluster

import (
	"fmt"
	"sort"
	"time"

	"questionclusters/internal/domain"
	"questionclusters/internal/mocksem"
)

const (
	// KindFine 是自动/拆分得到的细簇；KindMerged 是人工合并簇。
	KindFine   = "fine"
	KindMerged = "merged"
)

// Engine 基于固定阈值重建细簇。它只读取问题事实层，
// 不修改任何问题的 CourseID / AskedAt。
type Engine struct {
	analyzer *mocksem.Analyzer
}

func NewEngine(analyzer *mocksem.Analyzer) *Engine {
	return &Engine{analyzer: analyzer}
}

type groupKey struct {
	courseID  string
	chapterID string
	concept   string
}

// BuildFineClustersFromAnnotated 对已经标注过的问题直接分组。
// 重跑走这条路径：多义拆分/人工消歧得到的 Concepts 不被退回，
// 问题自身的 CourseID 与 AskedAt 也原样保留。
func (e *Engine) BuildFineClustersFromAnnotated(questions []domain.Question, threshold float64, at time.Time) []domain.Cluster {
	return e.group(questions, threshold, at)
}

// BuildFineClusters 对问题做本地语义标注后重建细簇，
// 返回的簇顺序、成员顺序都是确定性的，可安全重跑比对。
func (e *Engine) BuildFineClusters(questions []domain.Question, threshold float64, at time.Time) []domain.Cluster {
	annotated := e.analyzer.AnalyzeAmbiguousAll(questions)
	return e.group(annotated, threshold, at)
}

func (e *Engine) group(annotated []domain.Question, threshold float64, at time.Time) []domain.Cluster {
	conceptGroups := map[groupKey][]domain.Question{}
	var lexicalQuestions []domain.Question
	for _, question := range annotated {
		concept := mocksem.FirstConcept(question)
		if concept == "" {
			lexicalQuestions = append(lexicalQuestions, question)
			continue
		}
		key := groupKey{question.CourseID, question.ChapterID, concept}
		conceptGroups[key] = append(conceptGroups[key], question)
	}

	var clusters []domain.Cluster
	for key, members := range conceptGroups {
		clusters = append(clusters, newFineCluster(key.courseID, key.chapterID, key.concept, members, at))
	}

	lexicalClusters := buildLexicalClusters(lexicalQuestions, threshold, at)
	clusters = append(clusters, lexicalClusters...)

	sortClusters(clusters)
	return clusters
}

func newFineCluster(courseID, chapterID, concept string, members []domain.Question, at time.Time) domain.Cluster {
	sortQuestions(members)
	representative, source := PickRepresentative(members)
	ids := questionIDs(members)
	return domain.Cluster{
		ID:               FineID(courseID, chapterID, concept),
		Kind:             KindFine,
		Signature:        FineSignature(courseID, chapterID, concept),
		CourseID:         courseID,
		ChapterID:        chapterID,
		Concept:          concept,
		AutoName:         fmt.Sprintf("%s / %s / %s", courseID, chapterID, concept),
		QuestionIDs:      ids,
		RepresentativeID: representative.ID,
		Representative:   source,
		CreatedAt:        at,
		UpdatedAt:        at,
	}
}

// buildLexicalClusters 只对没有 mock 概念的问题启用措辞相似度，
// 且仍以 (课程,章节) 为硬边界；阈值变化只影响这里的分组成员。
func buildLexicalClusters(questions []domain.Question, threshold float64, at time.Time) []domain.Cluster {
	scope := map[groupKey][]domain.Question{}
	for _, question := range questions {
		key := groupKey{question.CourseID, question.ChapterID, "lexical"}
		scope[key] = append(scope[key], question)
	}

	var clusters []domain.Cluster
	for key, members := range scope {
		sortQuestions(members)
		used := make([]bool, len(members))
		for anchorIndex := range members {
			if used[anchorIndex] {
				continue
			}
			var group []domain.Question
			for candidateIndex := anchorIndex; candidateIndex < len(members); candidateIndex++ {
				if used[candidateIndex] {
					continue
				}
				score := mocksem.Similarity(members[anchorIndex].Tokens, members[candidateIndex].Tokens)
				if anchorIndex == candidateIndex || score >= threshold {
					group = append(group, members[candidateIndex])
					used[candidateIndex] = true
				}
			}
			concept := lexicalConcept(group)
			cluster := newFineCluster(key.courseID, key.chapterID, concept, group, at)
			clusters = append(clusters, cluster)
		}
	}
	return clusters
}

// lexicalConcept 用组内最早问题 ID 命名词汇簇，保证身份确定。
func lexicalConcept(members []domain.Question) string {
	if len(members) == 0 {
		return "lexical"
	}
	return "措辞相似#" + members[0].ID
}

func questionIDs(members []domain.Question) []string {
	ids := make([]string, 0, len(members))
	for _, question := range members {
		ids = append(ids, question.ID)
	}
	return ids
}

func sortQuestions(members []domain.Question) {
	sort.SliceStable(members, func(i, j int) bool {
		if members[i].AskedAt.Equal(members[j].AskedAt) {
			return members[i].ID < members[j].ID
		}
		return members[i].AskedAt.Before(members[j].AskedAt)
	})
}

func sortClusters(clusters []domain.Cluster) {
	sort.SliceStable(clusters, func(i, j int) bool {
		if clusters[i].CourseID != clusters[j].CourseID {
			return clusters[i].CourseID < clusters[j].CourseID
		}
		if clusters[i].ChapterID != clusters[j].ChapterID {
			return clusters[i].ChapterID < clusters[j].ChapterID
		}
		return clusters[i].ID < clusters[j].ID
	})
}
