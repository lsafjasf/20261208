package ops

import (
	"errors"
	"fmt"
	"time"

	"questionclusters/internal/cluster"
	"questionclusters/internal/domain"
)

// Merge 把若干簇合并为一个簇。
// 跨课程合并直接拒绝：不同课程里相同措辞可能对应不同概念缺口；
// 跨章节合并允许，但要求同课程。被吸收簇完整归档，支持后续拆回。
func Merge(project *domain.Project, clusterIDs []string, actor string, at time.Time) (string, error) {
	if len(clusterIDs) < 2 {
		return "", errors.New("merge requires at least two clusters")
	}

	targets := make([]domain.Cluster, 0, len(clusterIDs))
	courseID := ""
	for _, id := range clusterIDs {
		index, ok := project.ClusterByID(id)
		if !ok {
			return "", errors.New("cluster not found: " + id)
		}
		target := project.Clusters[index]
		if courseID == "" {
			courseID = target.CourseID
		} else if target.CourseID != courseID {
			return "", fmt.Errorf("跨课程合并被拒绝：%s(%s) 与 %s(%s) 分属不同课程，跨课程相似只作旁证",
				id, target.CourseID, clusterIDs[0], courseID)
		}
		targets = append(targets, target)
	}

	mergedID := cluster.MergeID(clusterIDs)
	if _, exists := project.ClusterByID(mergedID); exists {
		return "", errors.New("merged cluster already exists: " + mergedID)
	}

	var memberIDs, absorbed []string
	chapters := map[string]bool{}
	for _, target := range targets {
		memberIDs = append(memberIDs, target.QuestionIDs...)
		absorbed = append(absorbed, target.ID)
		chapters[target.ChapterID] = true
		archive := domain.ArchivedCluster{
			Cluster:    target,
			Reason:     "merged",
			Superseded: mergedID,
			At:         at,
		}
		project.Archived = append(project.Archived, archive)
	}
	memberIDs = dedupe(memberIDs)

	representative, source := representativeOf(project, memberIDs)
	merged := domain.Cluster{
		ID:               mergedID,
		Kind:             cluster.KindMerged,
		Signature:        mergedID,
		CourseID:         courseID,
		ChapterID:        "multi-chapter",
		Concept:          "人工合并",
		AutoName:         fmt.Sprintf("%s / 人工合并簇 %s", courseID, mergedID),
		QuestionIDs:      memberIDs,
		RepresentativeID: representative.ID,
		Representative:   source,
		AbsorbedBy:       "",
		MergedFrom:       absorbed,
		CreatedAt:        at,
		UpdatedAt:        at,
	}

	remaining := project.Clusters[:0]
	for _, existing := range project.Clusters {
		keep := true
		for _, id := range clusterIDs {
			if existing.ID == id {
				keep = false
			}
		}
		if keep {
			remaining = append(remaining, existing)
		}
	}
	project.Clusters = append(remaining, merged)

	project.Operations = append(project.Operations, domain.Operation{
		Kind: "merge", At: at, Actor: actor,
		Detail: map[string]any{"mergedId": mergedID, "absorbed": absorbed},
	})
	project.UpdatedAt = at
	project.AddEvent("info", "合并簇 "+mergedID+" 吸收 "+fmt.Sprint(absorbed), at)
	return mergedID, nil
}

func representativeOf(project *domain.Project, ids []string) (domain.Question, domain.RepSource) {
	var members []domain.Question
	for _, id := range ids {
		if question, ok := project.QuestionByID(id); ok {
			members = append(members, question)
		}
	}
	return cluster.PickRepresentative(members)
}

func dedupe(items []string) []string {
	seen := map[string]bool{}
	out := items[:0]
	for _, item := range items {
		if seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}
