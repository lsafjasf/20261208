package cli

import (
	"fmt"

	"summaryrank/internal/backfill"
	"summaryrank/internal/model"
	"summaryrank/internal/rank"
	"summaryrank/internal/store"
	"summaryrank/internal/summary"
)

// cmdBackfill 在不污染冻结快照的前提下，对 from 轮次套用新数据，
// 只重排受影响段落并保护人工锁定结论。
func cmdBackfill(c Config, args []string) error {
	from, ok := flagValue(args, "--from")
	if !ok {
		return fmt.Errorf("backfill requires --from <round>")
	}
	target, _ := flagValue(args, "--target")
	metricsRel, _ := flagValue(args, "--metrics")
	paragraphsRel, _ := flagValue(args, "--paragraphs")
	backfillID, _ := flagValue(args, "--backfill-id")
	reason, _ := flagValue(args, "--reason")
	tag := flagName(args, "--tag", from+"-backfill")
	if target == "" || metricsRel == "" || paragraphsRel == "" || backfillID == "" {
		return fmt.Errorf("backfill requires --target --metrics --paragraphs --backfill-id")
	}

	st, err := store.LoadState(c.statePath())
	if err != nil {
		return err
	}
	beforeSnap, err := st.LoadSnapshot(c.stateDir(), from)
	if err != nil {
		return err
	}

	profile := beforeSnap.WeightProfile
	locks, err := loadLocks(c)
	if err != nil {
		return err
	}
	metrics, err := loadMetrics(c, metricsRel)
	if err != nil {
		return err
	}

	// 回刷只取与 from 轮同 ID 的指标，新增指标留给下一冻结轮次。
	oldIDs := map[string]bool{}
	for _, m := range beforeSnap.Metrics {
		oldIDs[m.ID] = true
	}
	filtered := filterExisting(metrics, oldIDs)
	newRanking := rank.Run(profile.ProfileID, profile.Weights, profile.Scales, filtered)

	// 先计算回刷前后变化的指标，再在 r1 段落集合上重写受影响自动段落。
	changedIDs := changedMetricIDs(beforeSnap.Metrics, filtered)
	paragraphs := backfill.ComposeParagraphs(
		beforeSnap.Paragraphs, changedIDs, filtered, newRanking, profile.Weights)
	_ = paragraphsRel

	afterSnap := beforeSnap
	afterSnap.Metrics = filtered
	afterSnap.Paragraphs = paragraphs
	afterSnap.Locks = locks
	// 回刷是同一轮次内的重排，轮次 ID 与冻结快照保持一致；
	// target 仅用于隔离中间状态，不写进面向读者的摘要。
	afterSnap.RoundID = beforeSnap.RoundID

	prevSummary := buildSummary(beforeSnap, c.Now)
	prevRank := map[string]int{}
	for _, p := range prevSummary.Paragraphs {
		prevRank[p.ParagraphID] = p.Rank
	}
	newSummary := summary.BuildBackfill(afterSnap, newRanking, c.Now, prevRank, changedIDs)

	report := backfill.Plan(backfillID, reason, c.Now,
		beforeSnap, afterSnap, prevSummary.Paragraphs, newSummary.Paragraphs)

	if err := writeSummaryNamed(c, tag, newSummary, &report); err != nil {
		return err
	}
	fmt.Printf("backfill %s applied on top of %s; changed metrics %d; preserved locks %v\n",
		backfillID, from, len(report.ChangedMetricIDs), report.LockedConclusionsPreserved)
	return nil
}

func filterExisting(metrics []model.Metric, old map[string]bool) []model.Metric {
	var out []model.Metric
	for _, m := range metrics {
		if old[m.ID] {
			out = append(out, m)
		}
	}
	return out
}

func changedMetricIDs(before, after []model.Metric) []string {
	byID := map[string]model.Metric{}
	for _, m := range before {
		byID[m.ID] = m
	}
	var ids []string
	for _, m := range after {
		old, ok := byID[m.ID]
		if !ok {
			continue
		}
		if fingerprint(old) != fingerprint(m) {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

func fingerprint(m model.Metric) string {
	return backfill.MetricFingerprint(m)
}
