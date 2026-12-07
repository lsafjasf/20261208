package bank

import (
	"fmt"
	"sort"
	"strings"
)

// Merge combines any number of banks and reports every retained variant. The
// operation is deterministic and idempotent for already merged output.
func Merge(banks ...Bank) (Bank, MergeReport) {
	inputCount := 0
	ordered := make([]Question, 0)
	for _, b := range banks {
		for _, q := range b.Questions {
			inputCount++
			ordered = append(ordered, cloneQuestion(q))
		}
	}

	groups := make(map[string]int)
	merged := make([]Question, 0, len(ordered))
	duplicates := 0
	for _, q := range ordered {
		if q.ID == "" {
			q.ID = "q-" + dedupeKey(q)[:12]
		}
		if q.Variant != nil {
			q.Variant.ApplicableCourses = mergeStrings(
				q.Variant.ApplicableCourses,
				q.Courses,
			)
		}
		key := mergeIdentity(q)
		if idx, ok := groups[key]; ok {
			mergeInto(&merged[idx], q)
			duplicates++
			continue
		}
		q.SourceIDs = mergeStrings(q.SourceIDs, []string{q.ID})
		groups[key] = len(merged)
		merged = append(merged, q)
	}

	byStem := make(map[string][]int)
	stemOrder := make([]string, 0)
	for i, q := range merged {
		key := stemKey(q)
		if _, ok := byStem[key]; !ok {
			stemOrder = append(stemOrder, key)
		}
		byStem[key] = append(byStem[key], i)
	}

	clusters := make([]ClusterReport, 0, len(stemOrder))
	seenClusters := make(map[string]bool)
	for _, key := range stemOrder {
		indexes := byStem[key]
		refIdx := chooseReference(merged, indexes)
		ref := merged[refIdx]
		cluster := ClusterReport{
			ClusterID:   clusterID(ref),
			QuestionIDs: make([]string, 0, len(indexes)),
		}
		if seenClusters[cluster.ClusterID] {
			cluster.ClusterID = "cluster-" + key[:16]
			seenClusters[cluster.ClusterID] = true
		} else {
			seenClusters[cluster.ClusterID] = true
		}

		for _, idx := range indexes {
			q := &merged[idx]
			cluster.QuestionIDs = append(cluster.QuestionIDs, q.ID)
			if idx == refIdx {
				continue
			}
			if q.Variant == nil {
				q.Variant = &Variant{
					GroupID:     cluster.ClusterID,
					ReferenceID: ref.ID,
					AnswerDifference: AnswerDifference{
						Reference: ref.Answer,
						Variant:   q.Answer,
						Note:      differenceNote(ref, *q),
					},
					ApplicableCourses: mergeStrings(nil, q.Courses),
				}
			} else {
				q.Variant.GroupID = cluster.ClusterID
				q.Variant.ReferenceID = ref.ID
				q.Variant.AnswerDifference = AnswerDifference{
					Reference: ref.Answer,
					Variant:   q.Answer,
					Note:      differenceNote(ref, *q),
				}
				q.Variant.ApplicableCourses = mergeStrings(
					q.Variant.ApplicableCourses,
					q.Courses,
				)
			}
			cluster.VariantQuestionIDs = append(cluster.VariantQuestionIDs, q.ID)
		}
		clusters = append(clusters, cluster)
	}

	report := MergeReport{
		InputQuestions:   inputCount,
		OutputQuestions:  len(merged),
		DuplicatesMerged: duplicates,
		Clusters:         clusters,
	}
	return Bank{Questions: merged}, report
}

func chooseReference(questions []Question, indexes []int) int {
	first := indexes[0]
	for _, idx := range indexes {
		if questions[idx].Variant == nil {
			return idx
		}
	}
	return first
}

func differenceNote(reference, variant Question) string {
	if normalizeKnowledgePoint(reference.KnowledgePoint) != normalizeKnowledgePoint(variant.KnowledgePoint) {
		return fmt.Sprintf(
			"知识点不同：%s / %s",
			reference.KnowledgePoint,
			variant.KnowledgePoint,
		)
	}
	if normalizeAnswer(reference.Answer) != normalizeAnswer(variant.Answer) {
		return "题干相同但答案口径不同"
	}
	return "同题干记录仍按变体保留"
}

func mergeInto(dst *Question, src Question) {
	mergedIDs := append([]string{src.ID}, src.SourceIDs...)
	dst.SourceIDs = mergeStrings(dst.SourceIDs, mergedIDs)
	dst.Courses = mergeStrings(dst.Courses, src.Courses)
	dst.Options = mergeStrings(dst.Options, src.Options)
	dst.Distractors = mergeStrings(dst.Distractors, src.Distractors)
	if dst.Variant != nil && src.Variant != nil {
		dst.Variant.ApplicableCourses = mergeStrings(
			dst.Variant.ApplicableCourses,
			src.Variant.ApplicableCourses,
		)
	}
	if dst.Answer == "" && src.Answer != "" {
		dst.Answer = src.Answer
	}
	if dst.KnowledgePoint == "" && src.KnowledgePoint != "" {
		dst.KnowledgePoint = src.KnowledgePoint
	}
}

func mergeStrings(dst, src []string) []string {
	if len(src) == 0 {
		return dst
	}
	seen := make(map[string]bool, len(dst)+len(src))
	out := make([]string, 0, len(dst)+len(src))
	for _, item := range dst {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	for _, item := range src {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return sortedStrings(out)
}

func sortedStrings(items []string) []string {
	out := append([]string(nil), items...)
	sort.Strings(out)
	return out
}

func cloneQuestion(q Question) Question {
	out := q
	out.Courses = append([]string(nil), q.Courses...)
	out.Options = append([]string(nil), q.Options...)
	out.Distractors = append([]string(nil), q.Distractors...)
	out.SourceIDs = append([]string(nil), q.SourceIDs...)
	if q.Variant != nil {
		v := *q.Variant
		v.ApplicableCourses = append([]string(nil), q.Variant.ApplicableCourses...)
		out.Variant = &v
	}
	return out
}
