// Package ops 承载人工与重跑操作：命名、合并、拆分、阈值调整重跑。
// 所有操作都通过同一工程对象留痕，并保持问题事实层不可变。
package ops

import (
	"errors"
	"time"

	"questionclusters/internal/domain"
)

// Rename 保存人工命名。命名挂在确定性 Signature 上而非易失簇 ID 上，
// 因此重跑后只要 (课程,章节,概念) 不变，名称就会自动恢复。
func Rename(project *domain.Project, clusterID, name, actor string, at time.Time) error {
	index, ok := project.ClusterByID(clusterID)
	if !ok {
		return errors.New("cluster not found: " + clusterID)
	}
	cluster := &project.Clusters[index]
	cluster.ManualName = name
	cluster.UpdatedAt = at
	if project.ManualNames == nil {
		project.ManualNames = map[string]domain.ManualName{}
	}
	project.ManualNames[cluster.Signature] = domain.ManualName{
		Name:      name,
		ClusterID: clusterID,
		NamedAt:   at,
	}
	project.Operations = append(project.Operations, domain.Operation{
		Kind: "rename", At: at, Actor: actor,
		Detail: map[string]any{"clusterId": clusterID, "signature": cluster.Signature, "name": name},
	})
	project.UpdatedAt = at
	project.AddEvent("info", "人工命名 "+clusterID+" -> "+name, at)
	return nil
}

// applyManualNames 在重跑后把按签名保存的人工命名挂回新簇。
func applyManualNames(project *domain.Project, clusters []domain.Cluster, at time.Time) {
	for index := range clusters {
		cluster := &clusters[index]
		if manual, ok := project.ManualNames[cluster.Signature]; ok {
			cluster.ManualName = manual.Name
			cluster.UpdatedAt = at
		}
	}
}
