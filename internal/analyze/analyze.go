// Package analyze 对分组答题样本做题目群体差异（DIF）分析。
// 规则：样本不足不下结论；差异需同时看显著性与效应量；语言/课程版本一并比较；
// 可疑项必须有教师说明才算闭环；所有题目版本的历史结果均保留。
package analyze

import (
	"fmt"
	"sort"

	"difcheck/internal/model"
	"difcheck/internal/stats"
)

const (
	StatusOK           = "no_evidence_of_difference"
	StatusSuspicious   = "suspicious_pending_teacher_note"
	StatusReviewed     = "reviewed_with_teacher_note"
	StatusInconclusive = "inconclusive_small_sample"
	StatusSuperseded   = "superseded_version_kept_for_history"

	CauseTranslation  = "possible_translation_version_difference"
	CauseCurriculum   = "possible_curriculum_version_difference"
	CauseMixed        = "mixed_language_and_curriculum_difference"
	CauseUnclassified = "unclassified_group_difference"
)

// Run 执行一次分析。history 为按 "itemID/version" 索引的历史记录（可为空）。
func Run(now string, rf model.ResponseFile, items []model.Item, th model.Thresholds,
	notes []model.TeacherNote, history map[string][]VersionHistory) Report {

	refID := referenceGroup(rf.Groups)
	tv := ThresholdsView{th.MinGroupSample, th.Alpha, th.MinEffectSize, th.MinOptionExpected}
	report := Report{
		GeneratedAt:      now,
		ReferenceGroupID: refID,
		Thresholds:       tv,
		VersionHistory:   map[string][]VersionHistory{},
	}

	noteIndex := indexNotes(notes)
	for _, item := range items {
		for _, ver := range item.Versions {
			ir := analyzeVersion(item, ver, rf, th, refID, noteIndex)
			report.Items = append(report.Items, ir)

			key := item.ID
			rec := RunRecord{RanAt: now, Thresholds: tv, Items: []ItemReport{ir}}
			hist := append(history[key], VersionHistory{
				ItemID:      item.ID,
				ItemVersion: ver.Version,
				Current:     ver.Version == item.CurrentVersion,
				Latest:      &rec,
				Runs:        buildRuns(history[key], ver.Version, rec),
			})
			// 历史记录去重并按版本排序，同一版本只保留最新一条汇总。
			hist = compactHistory(hist, item.CurrentVersion)
			report.VersionHistory[key] = hist
		}
	}
	sort.Slice(report.Items, func(i, j int) bool {
		if report.Items[i].ItemID == report.Items[j].ItemID {
			return report.Items[i].ItemVersion < report.Items[j].ItemVersion
		}
		return report.Items[i].ItemID < report.Items[j].ItemID
	})
	return report
}

func analyzeVersion(item model.Item, ver model.ItemVersion, rf model.ResponseFile,
	th model.Thresholds, refID string, noteIndex map[string]model.TeacherNote) ItemReport {

	ir := ItemReport{ItemID: item.ID, ItemVersion: ver.Version,
		IsCurrent: ver.Version == item.CurrentVersion}

	optionOrder := sortedOptions(ver.Options)
	groupAgg := map[string]*aggregator{}
	for _, g := range rf.Groups {
		groupAgg[g.ID] = newAggregator(g, optionOrder, ver.Answer)
	}
	for _, resp := range rf.Responses {
		if resp.ItemID == item.ID && resp.ItemVersion == ver.Version {
			if agg, ok := groupAgg[resp.GroupID]; ok {
				agg.add(resp)
			}
		}
	}

	ref := groupAgg[refID]
	var orderedGroups []string
	for _, g := range rf.Groups {
		orderedGroups = append(orderedGroups, g.ID)
	}
	for _, gid := range orderedGroups {
		agg := groupAgg[gid]
		gr := agg.result(th.MinGroupSample)
		ir.Groups = append(ir.Groups, gr)
		if gid == refID {
			continue
		}
		ir.Comparisons = append(ir.Comparisons, compare(gid, refID, agg, ref, th))
	}

	ir.AnyFlag = false
	allSmall := true
	for _, c := range ir.Comparisons {
		if c.MeetsThreshold {
			allSmall = false
		}
		if c.Flagged {
			ir.AnyFlag = true
		}
	}

	if !ir.IsCurrent {
		ir.Status = StatusSuperseded
		return ir
	}

	switch {
	case ir.AnyFlag:
		if note, ok := noteIndex[noteKey(item.ID, ver.Version)]; ok {
			ir.Status = StatusReviewed
			ir.TeacherNote = &TeacherNoteInfo{
				Teacher: note.Teacher, Conclusion: note.Conclusion,
				Note: note.Note, RecordedAt: note.RecordedAt,
			}
		} else {
			ir.Status = StatusSuspicious
		}
	case allSmall:
		ir.Status = StatusInconclusive
	default:
		ir.Status = StatusOK
	}
	return ir
}

func compare(gid, refID string, agg, ref *aggregator, th model.Thresholds) Comparison {
	c := Comparison{GroupID: gid, ReferenceID: refID}
	c.MeetsThreshold = agg.n >= th.MinGroupSample && ref.n >= th.MinGroupSample
	if !c.MeetsThreshold {
		c.SuspectedCause = "sample_below_threshold"
		c.Reason = fmt.Sprintf("群体样本 n=%d 或参照组 n=%d 低于门槛 %d，证据不足，不能归咎题目",
			agg.n, ref.n, th.MinGroupSample)
		return c
	}

	c.RateGap = agg.rate() - ref.rate()
	c.EffectSize = abs(c.RateGap)
	c.Z, c.PValue = stats.ZTestProportions(ref.n, ref.correct, agg.n, agg.correct)

	obs := buildObserved(agg, ref)
	chi2, df, p, low, minExp := stats.ChiSquareHomogeneity(obs)
	_ = df
	c.Chi2, c.Chi2PValue, c.Chi2Unreliable, c.MinExpected = chi2, p, low, minExp

	c.Significant = c.PValue < th.Alpha && c.EffectSize >= th.MinEffectSize
	c.Chi2Significant = c.Chi2PValue < th.Alpha && !c.Chi2Unreliable
	c.Flagged = c.Significant || c.Chi2Significant

	if c.Flagged {
		c.SuspectedCause = classifyCause(agg.group, ref.group)
		c.Reason = explain(c)
	} else {
		c.SuspectedCause = "none"
		c.Reason = "正确率与答题分布均未达到可疑差异标准"
	}
	return c
}

func classifyCause(g, ref model.Group) string {
	langDiff := g.Language != ref.Language
	currDiff := g.Curriculum != ref.Curriculum
	switch {
	case langDiff && currDiff:
		return CauseMixed
	case langDiff:
		return CauseTranslation
	case currDiff:
		return CauseCurriculum
	default:
		return CauseUnclassified
	}
}

func explain(c Comparison) string {
	s := fmt.Sprintf("正确率差异 %.2f，z=%.2f，p=%.4f", c.RateGap, c.Z, c.PValue)
	if c.Chi2Significant {
		s += fmt.Sprintf("；选项分布卡方=%.2f，p=%.4f", c.Chi2, c.Chi2PValue)
	}
	return s
}

func referenceGroup(groups []model.Group) string {
	for _, g := range groups {
		if g.Language == "zh" && g.Curriculum == "v2024" {
			return g.ID
		}
	}
	return groups[0].ID
}

func indexNotes(notes []model.TeacherNote) map[string]model.TeacherNote {
	m := map[string]model.TeacherNote{}
	for _, n := range notes {
		m[noteKey(n.ItemID, n.Version)] = n
	}
	return m
}

func noteKey(itemID, version string) string { return itemID + "/" + version }

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func sortedOptions(options map[string]map[string]string) []string {
	keys := make([]string, 0, len(options))
	for k := range options {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func buildObserved(agg, ref *aggregator) [][]int {
	rows := make([][]int, 2)
	for _, opt := range agg.optionOrder {
		rows[0] = append(rows[0], ref.optionCount[opt])
		rows[1] = append(rows[1], agg.optionCount[opt])
	}
	return rows
}

func buildRuns(prev []VersionHistory, version string, rec RunRecord) []RunRecord {
	for _, vh := range prev {
		if vh.ItemVersion == version {
			return append(vh.Runs, rec)
		}
	}
	return []RunRecord{rec}
}

func compactHistory(hist []VersionHistory, currentVersion string) []VersionHistory {
	latestByVersion := map[string]VersionHistory{}
	for _, vh := range hist {
		vh.Current = vh.ItemVersion == currentVersion
		latestByVersion[vh.ItemVersion] = vh
	}
	out := make([]VersionHistory, 0, len(latestByVersion))
	for _, vh := range latestByVersion {
		out = append(out, vh)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ItemVersion < out[j].ItemVersion })
	return out
}
