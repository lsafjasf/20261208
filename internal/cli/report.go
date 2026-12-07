package cli

import (
	"fmt"
	"sort"
	"strings"

	"nlqlineage/internal/model"
	"nlqlineage/internal/pipeline"
)

func header(title string) {
	fmt.Println("\n=== " + title + " ===")
}

func printIngest(in pipeline.IngestResult) {
	fmt.Println("血缘 ID:", in.LineageID)
	for _, rr := range in.Replays {
		rec := rr.Reconcile
		verdict := "可发布"
		if !rec.Publishable {
			verdict = "拦截"
		}
		fmt.Printf("- 候选 %s：口径一致=%t，数值一致=%t => %s\n",
			rr.CandidateID, rec.CaliberMatch, rec.NumericConsistent, verdict)
		keys := make([]string, 0, len(rec.Details))
		for k := range rec.Details {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			c := rec.Details[k]
			fmt.Printf("    键=%s 表格=%g 图=%g 差额=%g 一致=%t\n",
				c.Key, c.TableValue, c.ChartValue, c.Delta, c.Consistent)
		}
		for _, reason := range rec.Reasons {
			fmt.Println("    原因:", reason)
		}
	}
}

func printBlocked(b *model.PublishBlocked) {
	fmt.Println("已拦截候选:", b.CandidateID)
	for _, reason := range b.Reasons {
		fmt.Println("  -", reason)
	}
	for _, c := range b.Conflicts {
		fmt.Printf("  冲突键=%s 表格=%g 图=%g\n", c.Key, c.TableValue, c.ChartValue)
	}
}

func printBundle(label string, b *model.Bundle) {
	c := b.Coord
	fmt.Printf("%s：版本 v%d 事件#%d\n", label, c.Version, c.EventIndex)
	fmt.Println("  内容哈希:", c.ContentHash)
	fmt.Println("  链上哈希:", c.RevisionHash)
	fmt.Println("  快照文件:", b.SnapshotPath)
	fmt.Println("  查询候选:", b.Query.Candidate.ID, "| 可视化绑定:",
		b.Chart.Viz.ChartType, b.Chart.Viz.Dimension, b.Chart.Viz.Measure)
	fmt.Println("  三方互查:", refs(b.Query.CrossRefs))
	fmt.Println("  摘要:", b.Summary.Text)
	fmt.Println("  落选留痕:")
	for _, rc := range b.Selection.RejectedCandidates {
		fmt.Printf("    - %s [%s] %s\n", rc.CandidateID, rc.Source, rc.Reason)
	}
}

func refs(refs []model.ArtifactRef) string {
	parts := make([]string, 0, len(refs))
	for _, ref := range refs {
		parts = append(parts, fmt.Sprintf("%s(v%d)", ref.Kind, ref.Coord.Version))
	}
	return strings.Join(parts, ", ")
}

func printRollback(r model.RollbackRecord) {
	fmt.Printf("回退到目标版本 v%d，撤回版本: %v\n",
		r.TargetCoord.Version, r.WithdrawnVersions)
	fmt.Println("  原因:", r.Reason)
}

func printReopened(ls *pipeline.LineageState, activeVersion int) {
	fmt.Println("重建血缘:", ls.LineageID, "活跃版本 v"+itoa(ls.ActiveVersion))
	for _, v := range ls.Versions() {
		b := ls.Bundles[v]
		fmt.Printf("  v%d 状态=%s 链哈希=%s\n", v, b.Status, b.Coord.RevisionHash)
	}
	if ls.ActiveVersion != activeVersion {
		fmt.Println("  警告: 活跃版本与预期不符")
	}
	fmt.Println("拦截记录数:", len(ls.BlockedPublishes), "回退记录数:", len(ls.Rollbacks))
}

func itoa(v int) string {
	return fmt.Sprintf("%d", v)
}
