package reconcile

import (
	"fmt"
	"sort"

	"nlqlineage/internal/model"
)

const epsilon = 1e-9

// Compare 对单个候选的回放结果做口径对照。
// 口径不一致（解释字段/操作不同）或逐键数值冲突时，Publishable 为 false。
func Compare(rr model.ReplayResult) model.Reconciliation {
	rec := model.Reconciliation{
		CandidateID: rr.CandidateID,
		Details:     map[string]model.CellCompare{},
	}
	rec.CaliberMatch = sameCaliber(rr.TableExplain, rr.ChartExplain)

	keys := unionKeys(rr.TableValues, rr.ChartValues)
	allConsistent := true
	for _, key := range keys {
		tv, tOK := rr.TableValues[key]
		cv, cOK := rr.ChartValues[key]
		consistent := tOK && cOK && abs(tv-cv) <= epsilon
		if !consistent {
			allConsistent = false
		}
		rec.Details[key] = model.CellCompare{
			Key:        key,
			TableValue: tv,
			ChartValue: cv,
			Delta:      cv - tv,
			Consistent: consistent,
		}
		if !consistent {
			rec.Conflicts = append(rec.Conflicts, model.KeyValueConflict{
				Key:        key,
				TableValue: tv,
				ChartValue: cv,
				Delta:      cv - tv,
				Reason:     conflictReason(key, tOK, cOK, tv, cv),
			})
		}
	}
	rec.NumericConsistent = allConsistent

	if !rec.CaliberMatch {
		rec.Reasons = append(rec.Reasons, fmt.Sprintf(
			"口径不一致：表格采用 %s(%s)，图采用 %s(%s)",
			rr.TableExplain.Operation, rr.TableExplain.Field,
			rr.ChartExplain.Operation, rr.ChartExplain.Field,
		))
	}
	for _, conflict := range rec.Conflicts {
		rec.Reasons = append(rec.Reasons,
			fmt.Sprintf("图内聚合与表格数值冲突（键=%s：表格=%g，图=%g，差额=%g）",
				conflict.Key, conflict.TableValue, conflict.ChartValue, conflict.Delta))
	}
	rec.Publishable = rec.CaliberMatch && rec.NumericConsistent
	return rec
}

func sameCaliber(a, b model.Explanation) bool {
	return a.Operation == b.Operation && a.Field == b.Field
}

func unionKeys(a, b map[string]float64) []string {
	seen := map[string]struct{}{}
	for k := range a {
		seen[k] = struct{}{}
	}
	for k := range b {
		seen[k] = struct{}{}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func conflictReason(key string, tOK, cOK bool, tv, cv float64) string {
	switch {
	case !tOK:
		return fmt.Sprintf("键 %q 仅存在于图结果，表格缺失（图值=%g）", key, cv)
	case !cOK:
		return fmt.Sprintf("键 %q 仅存在于表格结果，图缺失（表格值=%g）", key, tv)
	default:
		return fmt.Sprintf("键 %q 表格值 %g 与图聚合值 %g 不相等", key, tv, cv)
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
