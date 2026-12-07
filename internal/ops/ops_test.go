package ops

import (
	"testing"
	"time"

	"questionclusters/internal/cluster"
	"questionclusters/internal/domain"
	"questionclusters/internal/mocksem"
	"questionclusters/internal/seed"
)

func testProject(t *testing.T) (*domain.Project, *cluster.Engine, *mocksem.Analyzer, time.Time) {
	t.Helper()
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	analyzer := mocksem.New()
	engine := cluster.NewEngine(analyzer)
	questions := analyzer.AnalyzeAmbiguousAll(seed.Questions(at))
	project := &domain.Project{
		SchemaVersion: 1,
		ID:            "test",
		CreatedAt:     at,
		UpdatedAt:     at,
		Threshold:     domain.Threshold{Similarity: 0.35, UpdatedAt: at, Source: "test"},
		Questions:     questions,
		ManualNames:   map[string]domain.ManualName{},
		Clusters:      engine.BuildFineClusters(questions, 0.35, at),
	}
	return project, engine, analyzer, at
}

func findClusterID(t *testing.T, project *domain.Project, courseID, chapterID, concept string) string {
	t.Helper()
	for _, current := range project.Clusters {
		if current.CourseID == courseID && current.ChapterID == chapterID && current.Concept == concept {
			return current.ID
		}
	}
	t.Fatalf("cluster not found: %s/%s/%s", courseID, chapterID, concept)
	return ""
}

func TestQuestionCoordinatesImmutableAcrossRerun(t *testing.T) {
	project, engine, _, at := testProject(t)
	before := map[string]domain.Question{}
	for _, question := range project.Questions {
		before[question.ID] = question
	}

	Recluster(project, engine, 0.9, "tester", "threshold-tighten", at.Add(time.Minute))
	Recluster(project, engine, 0.1, "tester", "threshold-loosen", at.Add(2*time.Minute))

	for _, after := range project.Questions {
		original := before[after.ID]
		if after.CourseID != original.CourseID || !after.AskedAt.Equal(original.AskedAt) {
			t.Fatalf("问题 %s 的课程/时间被改写", after.ID)
		}
	}
}

func TestManualNameSurvivesRerun(t *testing.T) {
	project, engine, analyzer, at := testProject(t)
	polyID := findClusterID(t, project, seed.CourseGo, seed.ChapterPointer, "指针(待消歧)")
	created, err := SplitPolysemy(project, analyzer, polyID, "tester", at.Add(time.Minute))
	if err != nil || len(created) == 0 {
		t.Fatalf("拆分失败: %v", err)
	}
	if err := Rename(project, created[0], "稳定人工名称", "tester", at.Add(2*time.Minute)); err != nil {
		t.Fatalf("命名失败: %v", err)
	}

	Recluster(project, engine, 0.6, "tester", "rerun", at.Add(3*time.Minute))

	found := false
	for _, current := range project.Clusters {
		if current.ID == created[0] && current.ManualName == "稳定人工名称" {
			found = true
		}
	}
	if !found {
		t.Fatalf("重跑后人工命名丢失: %s", created[0])
	}
}

func TestCrossCourseMergeRejected(t *testing.T) {
	project, _, _, at := testProject(t)
	goID := findClusterID(t, project, seed.CourseGo, seed.ChapterPointer, "指针(待消歧)")
	osID := findClusterID(t, project, seed.CourseOS, seed.ChapterOSMem, "指针(待消歧)")

	if _, err := Merge(project, []string{goID, osID}, "tester", at); err == nil {
		t.Fatalf("跨课程合并必须被拒绝")
	}
}

func TestMergeAndUnmergeRoundTrip(t *testing.T) {
	project, _, analyzer, at := testProject(t)
	polyID := findClusterID(t, project, seed.CourseGo, seed.ChapterPointer, "指针(待消歧)")
	created, err := SplitPolysemy(project, analyzer, polyID, "tester", at)
	if err != nil || len(created) < 2 {
		t.Fatalf("应拆出至少两个细簇，got %d: %v", len(created), err)
	}

	membersBefore := unionMembers(project, created)
	mergedID, err := Merge(project, created, "tester", at.Add(time.Minute))
	if err != nil {
		t.Fatalf("同课程合并失败: %v", err)
	}
	if _, ok := project.ClusterByID(created[0]); ok {
		t.Fatalf("合并后原细簇应从当前簇移除")
	}

	restored, err := SplitMerged(project, mergedID, "tester", at.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("拆回失败: %v", err)
	}
	membersAfter := unionMembers(project, restored)
	if !sameSet(membersBefore, membersAfter) {
		t.Fatalf("拆回成员不一致 before=%v after=%v", membersBefore, membersAfter)
	}
}

func TestSplitBasisPersisted(t *testing.T) {
	project, _, analyzer, at := testProject(t)
	polyID := findClusterID(t, project, seed.CourseGo, seed.ChapterPointer, "指针(待消歧)")
	created, err := SplitPolysemy(project, analyzer, polyID, "tester", at)
	if err != nil {
		t.Fatalf("拆分失败: %v", err)
	}
	for _, id := range created {
		index, _ := project.ClusterByID(id)
		basis := project.Clusters[index].SplitBasis
		if len(basis) == 0 || basis[0].Source == "" || basis[0].Context == "" {
			t.Fatalf("簇 %s 缺少拆分依据", id)
		}
	}
}

func unionMembers(project *domain.Project, ids []string) []string {
	set := map[string]bool{}
	for _, id := range ids {
		index, ok := project.ClusterByID(id)
		if !ok {
			continue
		}
		for _, member := range project.Clusters[index].QuestionIDs {
			set[member] = true
		}
	}
	return keys(set)
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := map[string]bool{}
	for _, item := range a {
		set[item] = true
	}
	for _, item := range b {
		if !set[item] {
			return false
		}
	}
	return true
}

func keys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for item := range set {
		out = append(out, item)
	}
	return out
}
