package ops

import (
	"testing"
	"time"
)

func TestThresholdChangesOnlyLexicalGroups(t *testing.T) {
	project, engine, _, at := testProject(t)

	countClusters := func() int { return len(project.Clusters) }
	baseline := countClusters()

	Recluster(project, engine, 0.9, "tester", "tighten", at.Add(time.Minute))
	tight := countClusters()

	Recluster(project, engine, 0.1, "tester", "loosen", at.Add(2*time.Minute))
	loose := countClusters()

	if tight <= baseline {
		t.Fatalf("阈值收紧应使词汇簇拆分、簇数增多: baseline=%d tight=%d", baseline, tight)
	}
	if loose >= tight {
		t.Fatalf("阈值放宽应使词汇簇合并、簇数减少: tight=%d loose=%d", tight, loose)
	}

	for _, question := range project.Questions {
		if question.AskedAt.IsZero() || question.CourseID == "" {
			t.Fatalf("阈值重跑破坏了问题坐标: %+v", question)
		}
	}
}
