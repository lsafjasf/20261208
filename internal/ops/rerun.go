package ops

import (
	"time"

	"questionclusters/internal/cluster"
	"questionclusters/internal/domain"
)

// Recluster 用（可能调整过的）阈值重建细簇。
// 不变量：
//   - 问题事实层完全不动，每条问题保留原 CourseID 与 AskedAt；
//   - 细簇身份由 (课程,章节,概念) 签名决定，人工命名按签名挂回；
//   - 已存在的人工合并簇保留，并以重建后的细簇成员为口径刷新；
//   - 阈值变化只影响措辞相似度分组，跨课程候选始终不参与。
func Recluster(project *domain.Project, engine *cluster.Engine, newThreshold float64, actor, trigger string, at time.Time) {
	oldThreshold := project.Threshold.Similarity
	project.Threshold = domain.Threshold{Similarity: newThreshold, UpdatedAt: at, Source: "manual-adjustment:" + actor}

	mergedClusters, fineClusters := partitionClusters(project.Clusters)

	fresh := engine.BuildFineClustersFromAnnotated(project.Questions, newThreshold, at)
	oldBasis := map[string][]domain.SplitBasis{}
	for _, old := range fineClusters {
		if len(old.SplitBasis) > 0 {
			oldBasis[old.Signature] = old.SplitBasis
		}
	}
	applyManualNames(project, fresh, at)
	for index := range fresh {
		if basis, ok := oldBasis[fresh[index].Signature]; ok {
			fresh[index].SplitBasis = basis
		}
	}

	if len(mergedClusters) > 0 {
		fresh = refreshMerged(project, fresh, mergedClusters, at)
	}

	project.Clusters = fresh
	project.Runs = append(project.Runs, domain.ClusteringRun{
		At:        at,
		Threshold: newThreshold,
		Trigger:   trigger,
		Clusters:  len(fresh),
		Notes:     noteThreshold(oldThreshold, newThreshold),
	})
	project.Operations = append(project.Operations, domain.Operation{
		Kind: "recluster", At: at, Actor: actor, Threshold: newThreshold,
		Detail: map[string]any{"oldThreshold": oldThreshold, "trigger": trigger},
	})
	project.UpdatedAt = at
	project.AddEvent("info", "重跑聚簇，阈值 "+formatFloat(oldThreshold)+" -> "+formatFloat(newThreshold), at)
}

// refreshMerged 用新细簇重新汇总合并簇成员：
// 找到原本被吸收签名对应的新细簇，合并其最新成员；
// 已消失的细簇只意味着它的问题被别的细簇吸收，问题本身不丢。
func refreshMerged(project *domain.Project, fresh []domain.Cluster, merged []domain.Cluster, at time.Time) []domain.Cluster {
	bySignature := map[string]domain.Cluster{}
	for _, fine := range fresh {
		bySignature[fine.Signature] = fine
	}

	archivedByMerged := map[string][]domain.Cluster{}
	for _, archived := range project.Archived {
		if archived.Reason == "merged" {
			archivedByMerged[archived.Superseded] = append(archivedByMerged[archived.Superseded], archived.Cluster)
		}
	}

	for _, mergedCluster := range merged {
		var memberIDs []string
		seen := map[string]bool{}
		add := func(ids []string) {
			for _, id := range ids {
				if !seen[id] {
					seen[id] = true
					memberIDs = append(memberIDs, id)
				}
			}
		}
		for _, archivedFine := range archivedByMerged[mergedCluster.ID] {
			if current, ok := bySignature[archivedFine.Signature]; ok {
				add(current.QuestionIDs)
				continue
			}
			add(archivedFine.QuestionIDs)
		}
		mergedCluster.QuestionIDs = memberIDs
		if representative, source := representativeOf(project, memberIDs); len(memberIDs) > 0 {
			mergedCluster.RepresentativeID = representative.ID
			mergedCluster.Representative = source
		}
		mergedCluster.UpdatedAt = at
		if manual, ok := project.ManualNames[mergedCluster.Signature]; ok {
			mergedCluster.ManualName = manual.Name
		}
		fresh = append(fresh, mergedCluster)
	}
	return fresh
}

func partitionClusters(clusters []domain.Cluster) (merged []domain.Cluster, fine []domain.Cluster) {
	for _, current := range clusters {
		if current.Kind == cluster.KindMerged {
			merged = append(merged, current)
		} else {
			fine = append(fine, current)
		}
	}
	return merged, fine
}

func noteThreshold(old, new float64) string {
	switch {
	case new > old:
		return "阈值收紧：措辞相似组合并减少，细组增多"
	case new < old:
		return "阈值放宽：更多措辞相近问题归入同组"
	default:
		return "阈值不变，按相同参数确定性重跑"
	}
}

func formatFloat(value float64) string {
	return trimFloat(value)
}
