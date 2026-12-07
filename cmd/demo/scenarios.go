package main

import (
	"fmt"
	"time"

	"questionclusters/internal/cluster"
	"questionclusters/internal/domain"
	"questionclusters/internal/evidence"
	"questionclusters/internal/mocksem"
	"questionclusters/internal/ops"
	"questionclusters/internal/seed"
)

// runFull 串起完整工作流，覆盖全部关键约束。
func runFull(project *domain.Project, engine *cluster.Engine, analyzer *mocksem.Analyzer, base time.Time) error {
	if err := runPolysemySplit(project, analyzer, base.Add(2*time.Minute)); err != nil {
		return err
	}
	if err := runMergeUnmerge(project, base.Add(4*time.Minute)); err != nil {
		return err
	}
	if err := runThreshold(project, engine, base.Add(6*time.Minute)); err != nil {
		return err
	}
	return runCrossCourse(project, base.Add(8*time.Minute))
}

// runPolysemySplit 演示多义“指针”簇按 mock 上下文拆成细组，
// 拆分依据与代表来源写入 JSON。
func runPolysemySplit(project *domain.Project, analyzer *mocksem.Analyzer, at time.Time) error {
	polyID := findClusterByConcept(project, seed.CourseGo, seed.ChapterPointer, "指针(待消歧)")
	if polyID == "" {
		return fmt.Errorf("polysemy cluster not found")
	}
	created, err := ops.SplitPolysemy(project, analyzer, polyID, "teacher-li", at)
	if err != nil {
		return err
	}
	for _, id := range created {
		name := "人工命名-" + id
		if err := ops.Rename(project, id, name, "teacher-li", at.Add(time.Minute)); err != nil {
			return err
		}
	}
	return nil
}

// runMergeUnmerge 演示同课程合并、跨课程合并被拒、再拆回细组。
func runMergeUnmerge(project *domain.Project, at time.Time) error {
	if findClusterByConcept(project, seed.CourseGo, seed.ChapterPointer, "指针地址与解引用") == "" {
		if err := runPolysemySplit(project, mocksem.New(), at.Add(-time.Minute)); err != nil {
			return err
		}
	}
	goClusterA := findClusterByConcept(project, seed.CourseGo, seed.ChapterPointer, "指针地址与解引用")
	goClusterB := findClusterByConcept(project, seed.CourseGo, seed.ChapterPointer, "nil指针接收者")
	if goClusterA == "" || goClusterB == "" {
		return fmt.Errorf("pointer fine clusters missing")
	}
	mergedID, err := ops.Merge(project, []string{goClusterA, goClusterB}, "teacher-li", at)
	if err != nil {
		return err
	}

	osCluster := findClusterByConcept(project, seed.CourseOS, seed.ChapterOSMem, "指针(待消歧)")
	if osCluster != "" {
		if _, err := ops.Merge(project, []string{mergedID, osCluster}, "teacher-li", at.Add(30*time.Second)); err == nil {
			return fmt.Errorf("cross-course merge must be rejected")
		} else {
			project.AddEvent("warn", "跨课程合并被拦截："+err.Error(), at.Add(30*time.Second))
		}
	}

	restored, err := ops.SplitMerged(project, mergedID, "teacher-li", at.Add(time.Minute))
	if err != nil {
		return err
	}
	project.AddEvent("info", fmt.Sprintf("合并簇 %s 已拆回 %v", mergedID, restored), at.Add(time.Minute))
	return nil
}

// runThreshold 演示阈值调整重跑：问题原课程与时间不变，
// 人工命名按确定性签名保留。
func runThreshold(project *domain.Project, engine *cluster.Engine, at time.Time) error {
	ops.Recluster(project, engine, 0.6, "teacher-li", "threshold-tighten", at)
	ops.Recluster(project, engine, 0.35, "teacher-li", "threshold-restore", at.Add(time.Minute))
	return nil
}

// runCrossCourse 只生成旁证链接，不参与聚簇。
func runCrossCourse(project *domain.Project, at time.Time) error {
	project.Links = evidence.BuildLinks(project.Questions, 0.12)
	project.AddEvent("info", fmt.Sprintf("生成 %d 条跨课程旁证（不参与聚簇）", len(project.Links)), at)
	project.UpdatedAt = at
	return nil
}

func findClusterByConcept(project *domain.Project, courseID, chapterID, concept string) string {
	for _, current := range project.Clusters {
		if current.CourseID == courseID && current.ChapterID == chapterID && current.Concept == concept {
			return current.ID
		}
	}
	return ""
}
