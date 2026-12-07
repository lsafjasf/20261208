package ops

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"questionclusters/internal/cluster"
	"questionclusters/internal/domain"
	"questionclusters/internal/mocksem"
)

// SplitMerged 把人工合并簇拆回被吸收的细组。
// 细簇（含成员、代表、命名、签名）从归档原样恢复，因此拆分可逆。
func SplitMerged(project *domain.Project, mergedID, actor string, at time.Time) ([]string, error) {
	index, ok := project.ClusterByID(mergedID)
	if !ok {
		return nil, errors.New("cluster not found: " + mergedID)
	}
	merged := project.Clusters[index]
	if merged.Kind != cluster.KindMerged {
		return nil, errors.New("only merged clusters can be unmerged: " + mergedID)
	}

	var restoredIDs []string
	var keptArchive []domain.ArchivedCluster
	for _, archived := range project.Archived {
		if archived.Superseded == mergedID && archived.Reason == "merged" {
			fine := archived.Cluster
			if manual, ok := project.ManualNames[fine.Signature]; ok {
				fine.ManualName = manual.Name
			}
			fine.UpdatedAt = at
			project.Clusters = append(project.Clusters, fine)
			restoredIDs = append(restoredIDs, fine.ID)
			continue
		}
		keptArchive = append(keptArchive, archived)
	}
	if len(restoredIDs) == 0 {
		return nil, errors.New("no archived fine clusters found for " + mergedID)
	}
	project.Archived = keptArchive

	remaining := project.Clusters[:0]
	for _, existing := range project.Clusters {
		if existing.ID != mergedID {
			remaining = append(remaining, existing)
		}
	}
	project.Clusters = remaining
	sort.SliceStable(project.Clusters, func(i, j int) bool {
		return project.Clusters[i].ID < project.Clusters[j].ID
	})

	project.Operations = append(project.Operations, domain.Operation{
		Kind: "split_merged", At: at, Actor: actor,
		Detail: map[string]any{"mergedId": mergedID, "restored": restoredIDs},
	})
	project.UpdatedAt = at
	project.AddEvent("info", fmt.Sprintf("合并簇 %s 拆回细组 %v", mergedID, restoredIDs), at)
	return restoredIDs, nil
}

// SplitPolysemy 针对未消歧的多义细簇，用 mock 上下文规则重新标注，
// 按消歧后的概念把成员分到新细簇。拆分依据（规则来源、上下文、
// 成员）写入 SplitBasis 并随 JSON 保留；仍无法消歧的成员留在原簇。
func SplitPolysemy(project *domain.Project, analyzer *mocksem.Analyzer, clusterID, actor string, at time.Time) ([]string, error) {
	index, ok := project.ClusterByID(clusterID)
	if !ok {
		return nil, errors.New("cluster not found: " + clusterID)
	}
	target := project.Clusters[index]

	var polysemous, resolved []domain.Question
	for _, id := range target.QuestionIDs {
		question, exists := project.QuestionByID(id)
		if !exists {
			continue
		}
		if mocksem.IsPolysemous(question) {
			polysemous = append(polysemous, question)
			continue
		}
		resolved = append(resolved, question)
	}
	if len(polysemous) == 0 {
		return nil, errors.New("cluster has no polysemous questions: " + clusterID)
	}

	byConcept := map[string][]domain.Question{}
	basisByConcept := map[string]domain.SplitBasis{}
	var unresolved []domain.Question
	for _, question := range polysemous {
		annotated := analyzer.Analyze(question)
		concept := resolveConcept(annotated)
		if concept == nil {
			unresolved = append(unresolved, question)
			continue
		}
		syncQuestionAnnotations(project, question.ID, annotated)
		byConcept[concept.Name] = append(byConcept[concept.Name], annotated)
		basis := basisByConcept[concept.Name]
		if basis.At.IsZero() {
			basis = domain.SplitBasis{
				At:         at,
				ParentID:   clusterID,
				SubConcept: concept.Name,
				Source:     concept.Source,
				Context:    concept.Context,
			}
		}
		basis.MemberIDs = append(basis.MemberIDs, annotated.ID)
		basisByConcept[concept.Name] = basis
	}

	var created []string
	for concept, members := range byConcept {
		fine := buildFineFromSplit(target.CourseID, target.ChapterID, concept, members, at)
		fine.SplitBasis = append(fine.SplitBasis, basisByConcept[concept])
		if manual, ok := project.ManualNames[fine.Signature]; ok {
			fine.ManualName = manual.Name
		}
		project.Clusters = append(project.Clusters, fine)
		created = append(created, fine.ID)
	}

	leftover := append(resolved, unresolved...)
	target.QuestionIDs = idsOf(leftover)
	if representative, source := representativeOf(project, target.QuestionIDs); len(target.QuestionIDs) > 0 {
		target.RepresentativeID = representative.ID
		target.Representative = source
	}
	target.UpdatedAt = at

	project.Operations = append(project.Operations, domain.Operation{
		Kind: "split_polysemy", At: at, Actor: actor,
		Detail: map[string]any{"parentId": clusterID, "created": created, "unresolved": idsOf(unresolved)},
	})
	project.UpdatedAt = at
	project.AddEvent("info", fmt.Sprintf("多义簇 %s 拆出 %v，残留 %d 条", clusterID, created, len(unresolved)), at)
	return created, nil
}

func buildFineFromSplit(courseID, chapterID, concept string, members []domain.Question, at time.Time) domain.Cluster {
	sort.SliceStable(members, func(i, j int) bool {
		if members[i].AskedAt.Equal(members[j].AskedAt) {
			return members[i].ID < members[j].ID
		}
		return members[i].AskedAt.Before(members[j].AskedAt)
	})
	representative, source := cluster.PickRepresentative(members)
	return domain.Cluster{
		ID:               cluster.FineID(courseID, chapterID, concept),
		Kind:             cluster.KindFine,
		Signature:        cluster.FineSignature(courseID, chapterID, concept),
		CourseID:         courseID,
		ChapterID:        chapterID,
		Concept:          concept,
		AutoName:         fmt.Sprintf("%s / %s / %s", courseID, chapterID, concept),
		QuestionIDs:      idsOf(members),
		RepresentativeID: representative.ID,
		Representative:   source,
		CreatedAt:        at,
		UpdatedAt:        at,
	}
}

func idsOf(members []domain.Question) []string {
	ids := make([]string, 0, len(members))
	for _, question := range members {
		ids = append(ids, question.ID)
	}
	return ids
}

// resolveConcept 返回拆分时用于消歧的候选概念：
// Analyze 重标注后首个非 Polysemy 概念即拆分目标；
// 全部仍为多义兜底时返回 nil，成员留在原簇等待人工处理。
func resolveConcept(question domain.Question) *domain.Concept {
	for index := range question.Concepts {
		if !question.Concepts[index].Polysemy {
			return &question.Concepts[index]
		}
	}
	return nil
}

// syncQuestionAnnotations 把拆分时的消歧结果写回问题事实层，
// 只更新语义标注，不触碰 CourseID / AskedAt 等原始坐标。
func syncQuestionAnnotations(project *domain.Project, questionID string, annotated domain.Question) {
	for index := range project.Questions {
		if project.Questions[index].ID == questionID {
			project.Questions[index].Concepts = annotated.Concepts
			project.Questions[index].Tokens = annotated.Tokens
			return
		}
	}
}
