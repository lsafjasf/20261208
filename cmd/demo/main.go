// 端到端演示：本地 mock 语义 -> 按课程/章节/语义聚簇 ->
// 人工命名/合并/多义拆分 -> 阈值调整重跑 -> 跨课程旁证。
// 所有产物原子写入 data/project.json。
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"questionclusters/internal/cluster"
	"questionclusters/internal/domain"
	"questionclusters/internal/mocksem"
	"questionclusters/internal/seed"
	"questionclusters/internal/store"
)

const projectPath = "data/project.json"

func main() {
	scenario := flag.String("scenario", "full", "full|polysemy_split|merge_unmerge|threshold|cross_course")
	flag.Parse()

	base := time.Date(2026, 12, 8, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	analyzer := mocksem.New()
	engine := cluster.NewEngine(analyzer)

	project := bootstrap(base)
	initialClusters := engine.BuildFineClusters(project.Questions, project.Threshold.Similarity, base)
	project.Clusters = initialClusters
	project.Runs = append(project.Runs, domain.ClusteringRun{
		At: base, Threshold: project.Threshold.Similarity,
		Trigger: "initial", Clusters: len(initialClusters),
	})
	project.AddEvent("info", fmt.Sprintf("初始聚簇完成，共 %d 个细簇", len(initialClusters)), base)

	var err error
	switch *scenario {
	case "full":
		err = runFull(project, engine, analyzer, base)
	case "polysemy_split":
		err = runPolysemySplit(project, analyzer, base)
	case "merge_unmerge":
		err = runMergeUnmerge(project, base)
	case "threshold":
		err = runThreshold(project, engine, base)
	case "cross_course":
		err = runCrossCourse(project, base)
	default:
		err = fmt.Errorf("unknown scenario: %s", *scenario)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "demo failed:", err)
		os.Exit(1)
	}

	if err := store.Save(projectPath, project); err != nil {
		fmt.Fprintln(os.Stderr, "save failed:", err)
		os.Exit(1)
	}
	printSummary(project, *scenario)
}

func bootstrap(base time.Time) *domain.Project {
	questions := mocksem.New().AnalyzeAmbiguousAll(seed.Questions(base))
	return &domain.Project{
		SchemaVersion: 1,
		ID:            "feedback-clusters-20261208",
		CreatedAt:     base,
		UpdatedAt:     base,
		Threshold:     domain.Threshold{Similarity: 0.35, UpdatedAt: base, Source: "seed"},
		Questions:     questions,
		ManualNames:   map[string]domain.ManualName{},
	}
}
