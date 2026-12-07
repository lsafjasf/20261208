package ops

import (
	"testing"
	"time"

	"questionclusters/internal/seed"
)

func TestMergedClusterSurvivesRerun(t *testing.T) {
	project, engine, analyzer, at := testProject(t)
	polyID := findClusterID(t, project, seed.CourseGo, seed.ChapterPointer, "指针(待消歧)")
	created, err := SplitPolysemy(project, analyzer, polyID, "tester", at)
	if err != nil || len(created) < 2 {
		t.Fatalf("拆分准备失败: %v", err)
	}

	mergedID, err := Merge(project, created[:2], "tester", at.Add(time.Minute))
	if err != nil {
		t.Fatalf("合并失败: %v", err)
	}
	index, ok := project.ClusterByID(mergedID)
	membersBefore := append([]string(nil), project.Clusters[index].QuestionIDs...)

	Recluster(project, engine, 0.6, "tester", "rerun", at.Add(2*time.Minute))
	index, ok = project.ClusterByID(mergedID)
	if !ok {
		t.Fatalf("重跑后人工合并簇消失: %s", mergedID)
	}
	if !sameSet(membersBefore, project.Clusters[index].QuestionIDs) {
		t.Fatalf("重跑改变了合并簇成员 before=%v after=%v",
			membersBefore, project.Clusters[index].QuestionIDs)
	}
}

func TestRenameRequiresExistingCluster(t *testing.T) {
	project, _, _, at := testProject(t)
	if err := Rename(project, "missing", "x", "tester", at); err == nil {
		t.Fatalf("对不存在的簇命名应报错")
	}
}
