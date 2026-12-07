package backfill

import (
	"encoding/json"

	"summaryrank/internal/model"
	"summaryrank/internal/store"
	"summaryrank/internal/summary"
)

// ParagraphChange 描述回刷中单个段落的处置。
type ParagraphChange struct {
	ParagraphID         string   `json:"paragraphId"`
	Title               string   `json:"title"`
	Status              string   `json:"status"`
	AffectedMetricIDs   []string `json:"affectedMetricIds"`
	PreviousIndex       int      `json:"previousIndex"`
	NewIndex            int      `json:"newIndex"`
	PreviousRank        int      `json:"previousRank"`
	NewRank             int      `json:"newRank"`
	ConclusionShaBefore string   `json:"conclusionShaBefore"`
	ConclusionShaAfter  string   `json:"conclusionShaAfter"`
	ConclusionPreserved bool     `json:"conclusionPreserved"`
	Detail              string   `json:"detail"`
}

// Report 是回刷的元数据与逐段变化。
type Report struct {
	BackfillID                 string            `json:"backfillId"`
	Reason                     string            `json:"reason"`
	AppliedAt                  string            `json:"appliedAt"`
	FromRoundID                string            `json:"fromRoundId"`
	ReorderScope               string            `json:"reorderScope"`
	ChangedMetricIDs           []string          `json:"changedMetricIds"`
	ChangedMetricFingerprints  map[string]string `json:"changedMetricFingerprints"`
	ParagraphChanges           []ParagraphChange `json:"paragraphChanges"`
	LockedConclusionsPreserved []string          `json:"lockedConclusionsPreserved"`
}

// BackfillSummary 在普通摘要上附加回刷报告。
type BackfillSummary struct {
	summary.Summary
	Backfill *Report `json:"backfill,omitempty"`
}

func MetricFingerprint(m model.Metric) string {
	b, _ := json.Marshal(struct {
		ID         string         `json:"id"`
		Baseline   float64        `json:"baseline"`
		Value      float64        `json:"value"`
		SampleSize int            `json:"sampleSize"`
		Evidence   model.Evidence `json:"evidence"`
	}{
		ID:         m.ID,
		Baseline:   m.Baseline,
		Value:      m.Value,
		SampleSize: m.SampleSize,
		Evidence:   m.Evidence,
	})
	return store.Short(store.HashBytes(b))
}

// Plan 基于前后两轮快照与新排序，计算受影响范围与逐段变化。
func Plan(
	backfillID, reason, appliedAt string,
	before, after model.Snapshot,
	prevViews []summary.ParagraphView,
	newViews []summary.ParagraphView,
) Report {
	beforeMetric := map[string]model.Metric{}
	for _, m := range before.Metrics {
		beforeMetric[m.ID] = m
	}
	changed := map[string]bool{}
	fingerprints := map[string]string{}
	var changedIDs []string
	for _, m := range after.Metrics {
		old, ok := beforeMetric[m.ID]
		if !ok {
			continue // 全新指标归下一轮次，不属于回刷
		}
		of, nf := MetricFingerprint(old), MetricFingerprint(m)
		if of != nf {
			changed[m.ID] = true
			changedIDs = append(changedIDs, m.ID)
			fingerprints[m.ID] = of + "->" + nf
		}
	}

	lockByID := map[string]model.Lock{}
	for _, l := range after.Locks {
		lockByID[l.ParagraphID] = l
	}

	prevByID := map[string]summary.ParagraphView{}
	for _, v := range prevViews {
		prevByID[v.ParagraphID] = v
	}

	var changes []ParagraphChange
	var preserved []string
	for _, cur := range newViews {
		prev := prevByID[cur.ParagraphID]
		var affected []string
		for _, id := range cur.MetricIDs {
			if changed[id] {
				affected = append(affected, id)
			}
		}
		if affected == nil {
			affected = []string{}
		}
		lock, isLocked := lockByID[cur.ParagraphID]

		status := "unchanged"
		detail := "关联指标未发生回刷变化，段落文案与位置保持不变"
		reordered := cur.Rank != prev.Rank
		if len(affected) > 0 {
			switch {
			case isLocked && lock.PinPosition:
				status = "position_pinned"
				detail = "人工锁定且固定位置：结论以锁台账为准，不参与受影响槽位重排"
			case isLocked:
				status = "lock_preserved_reordered"
				detail = "人工锁定文案原样保留，按回刷后得分在受影响槽位内移动"
			default:
				if reordered {
					status = "auto_regenerated_reordered"
				} else {
					status = "auto_regenerated"
				}
				detail = "受影响自动段落已按新数据重写草稿，并按新得分重排"
			}
		}

		change := ParagraphChange{
			ParagraphID:         cur.ParagraphID,
			Title:               cur.Title,
			Status:              status,
			AffectedMetricIDs:   affected,
			PreviousIndex:       prev.Rank - 1,
			NewIndex:            cur.Rank - 1,
			PreviousRank:        prev.Rank,
			NewRank:             cur.Rank,
			ConclusionShaBefore: prev.ContentSha256,
			ConclusionShaAfter:  cur.ContentSha256,
			ConclusionPreserved: prev.ContentSha256 == cur.ContentSha256,
			Detail:              detail,
		}
		changes = append(changes, change)
		if isLocked && change.ConclusionPreserved {
			preserved = append(preserved, cur.ParagraphID)
		}
	}

	return Report{
		BackfillID:                 backfillID,
		Reason:                     reason,
		AppliedAt:                  appliedAt,
		FromRoundID:                before.RoundID,
		ReorderScope:               "affected_slots_only",
		ChangedMetricIDs:           changedIDs,
		ChangedMetricFingerprints:  fingerprints,
		ParagraphChanges:           changes,
		LockedConclusionsPreserved: preserved,
	}
}
