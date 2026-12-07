// Package explain builds the ordered candidate explanations for one run.
// Order is the batch-ordered CauseOrder; every run keeps all four slots so
// before/after conclusions can be compared one-to-one.
package explain

import (
	"fmt"
	"math"
	"sort"
	"strconv"

	"attribution/internal/aggregate"
	"attribution/internal/domain"
	"attribution/internal/timewin"
)

// Input carries everything needed to explain one window snapshot.
type Input struct {
	WindowID string
	Metric   string
	Baseline float64
	Snapshot domain.Snapshot
	PriorRun *domain.Run
	Records  []domain.Record
	Calibers []domain.Caliber
	Evidence []domain.Evidence
	Phase    string
}

// Deviation is the relative deviation of observed from baseline.
func Deviation(observed, baseline float64) float64 {
	if baseline == 0 {
		return 0
	}
	return (observed - baseline) / baseline
}

// AnomalyThreshold is the absolute relative deviation that opens a case.
const AnomalyThreshold = 0.20

// IsAnomaly reports whether a deviation crosses the review threshold.
func IsAnomaly(deviation float64) bool {
	return math.Abs(deviation) >= AnomalyThreshold
}

func amount(v float64) string {
	return strconv.FormatFloat(math.Round(v), 'f', 0, 64)
}

func direction(v float64) string {
	switch {
	case v > 0:
		return "rise"
	case v < 0:
		return "drop"
	default:
		return "neutral"
	}
}

func emptyIDs() []string { return []string{} }

func evidenceIDs(evs []domain.Evidence) []string {
	ids := make([]string, 0, len(evs))
	for _, e := range evs {
		ids = append(ids, e.EvidenceID)
	}
	return ids
}

func filterEvidence(all []domain.Evidence, window string, sources map[string]bool) []domain.Evidence {
	out := make([]domain.Evidence, 0)
	for _, e := range all {
		if e.WindowID == window && sources[e.Source] {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].EvidenceID < out[j].EvidenceID })
	return out
}

func lateReceipts(all []domain.Evidence, window string) []domain.Evidence {
	out := make([]domain.Evidence, 0)
	for _, e := range all {
		if e.WindowID == window && e.Source == domain.RequiredSource[domain.CauseLateData] &&
			(e.Kind == "late_ingest_receipt" || e.Kind == "ingest_receipt") {
			// Only a late/backfill receipt supports the late-data cause in
			// the explanation itself; ordinary nightly receipts are kept
			// for the dimension gate but do not mark the candidate supported.
			if e.Kind == "late_ingest_receipt" {
				out = append(out, e)
			}
		}
	}
	return out
}

// Build returns the four ordered explanations (seq 1..4).
func Build(in Input) []domain.Explanation {
	w := in.WindowID
	observed := in.Snapshot.Agg.Value
	activeCaliber, _ := findCaliber(in.Calibers, in.Snapshot.CaliberID, in.Metric)

	exps := make([]domain.Explanation, 0, len(domain.CauseOrder))
	for seq, cause := range domain.CauseOrder {
		ex := domain.Explanation{
			Seq:            seq + 1,
			Cause:          cause,
			Title:          domain.CauseTitles[cause],
			RequiredWindow: w,
			RequiredSource: domain.RequiredSource[cause],
			EvidenceIDs:    emptyIDs(),
		}
		switch cause {
		case domain.CauseLateData:
			buildLate(&ex, in, observed)
		case domain.CauseCaliberAdjust:
			buildCaliber(&ex, in, observed, activeCaliber)
		case domain.CauseBusiness:
			buildBusiness(&ex, in, observed, activeCaliber)
		case domain.CauseUnresolved:
			ex.Status = domain.StatusGap
			ex.Confidence, ex.Score, ex.Impact = 0, 0, 0
			ex.Direction = "neutral"
			ex.Rationale = fmt.Sprintf(
				"本次解释按批次顺序列出全部候选；没有任何候选拿到同时命中窗口 %s 与对应来源的证据，人工固定原因的闸门不会放行。", w)
		}
		exps = append(exps, ex)
	}
	return exps
}

func findCaliber(calibers []domain.Caliber, id, metric string) (domain.Caliber, bool) {
	for _, c := range calibers {
		if c.ID == id && c.Metric == metric {
			return c, true
		}
	}
	if len(calibers) > 0 {
		return calibers[0], false
	}
	return domain.Caliber{}, false
}

func buildLate(ex *domain.Explanation, in Input, observed float64) {
	w := in.WindowID
	gap := observed - in.Baseline
	receipts := lateReceipts(in.Evidence, w)

	var backfillDelta float64
	if in.PriorRun != nil {
		backfillDelta = observed - in.PriorRun.Observed
	}

	ex.Signals = map[string]any{
		"backfill_delta":    backfillDelta,
		"late_record_count": in.Snapshot.Agg.LateRecordCount,
		"late_value":        in.Snapshot.Agg.LateValue,
	}

	if len(receipts) > 0 {
		ids := evidenceIDs(receipts)
		ex.EvidenceIDs = ids
		ex.Status = domain.StatusSupported
		ex.Confidence, ex.Score = 0.95, 0.95
		ex.Impact = backfillDelta
		ex.Direction = direction(backfillDelta)
		priorObs := observed
		if in.PriorRun != nil {
			priorObs = in.PriorRun.Observed
		}
		ex.Rationale = fmt.Sprintf(
			"窗口 %s 已有 %d 条迟到记录入库（迟到金额 %s 元），入库回执 %s 同时命中该时间窗与来源 ingest_pipeline；回刷后窗口值由 %s 修正为 %s，移动 %s 元。",
			w, in.Snapshot.Agg.LateRecordCount, amount(in.Snapshot.Agg.LateValue),
			ids[0], amount(priorObs), amount(observed), amount(backfillDelta))
		return
	}

	ex.Status = domain.StatusGap
	ex.Confidence, ex.Score = 0.2, 0.2
	ex.Impact = gap
	ex.Direction = direction(gap)
	ex.Rationale = fmt.Sprintf(
		"窗口初值 %s 相对基线 %s 存在 %s 元缺口；若缺口由延迟入库的事件造成，回刷后应上修。当前没有同时命中窗口 %s 与来源 ingest_pipeline 的迟到回执，不能固定该原因。",
		amount(observed), amount(in.Baseline), amount(gap), w)
}

func buildCaliber(ex *domain.Explanation, in Input, observed float64, active domain.Caliber) {
	w := in.WindowID
	notices := filterEvidence(in.Evidence, w, map[string]bool{domain.RequiredSource[domain.CauseCaliberAdjust]: true})

	if len(notices) > 0 {
		notice := notices[0]
		prev, hasPrev := aggregate.PreviousCaliber(in.Calibers, active.ID, in.Metric)
		prevValue := observed
		caliberDelta := 0.0
		if hasPrev {
			prevValue = aggregate.ValueUnderCaliber(w, in.Metric, prev, in.Records)
			caliberDelta = observed - prevValue
			ex.Signals = map[string]any{
				"active_caliber_value":   observed,
				"caliber_delta":          caliberDelta,
				"previous_caliber_value": prevValue,
			}
		}
		ex.EvidenceIDs = evidenceIDs(notices)
		ex.Status = domain.StatusSupported
		ex.Confidence, ex.Score = 0.92, 0.92
		ex.Impact = caliberDelta
		ex.Direction = direction(caliberDelta)
		prevID := active.ID
		if hasPrev {
			prevID = prev.ID
		}
		ex.Rationale = fmt.Sprintf(
			"口径登记处通知 %s 命中窗口 %s：%s 生效后，本窗口按现行口径 %s 为 %s 元，沿用前一口径 %s 重算为 %s 元，口径切换解释差额 %s 元；该证据同时命中对应时间窗与来源。",
			notice.EvidenceID, w, active.ID, active.ID, amount(observed),
			prevID, amount(prevValue), amount(caliberDelta))
		return
	}

	ex.Status = domain.StatusGap
	ex.Confidence, ex.Score = 0.15, 0.15
	ex.Impact, ex.Direction = 0, "neutral"
	ex.Rationale = fmt.Sprintf(
		"窗口 %s 未检测到口径版本切换（现行 %s），也没有 caliber_registry 的口径调整通知。", w, active.ID)
}

func buildBusiness(ex *domain.Explanation, in Input, observed float64, active domain.Caliber) {
	w := in.WindowID
	bizSources := map[string]bool{"marketing_calendar": true, "analytics_traffic": true}
	biz := filterEvidence(in.Evidence, w, bizSources)

	comparableValue := observed
	_, hasPrev := aggregate.PreviousCaliber(in.Calibers, active.ID, in.Metric)
	if hasPrev {
		prev, _ := aggregate.PreviousCaliber(in.Calibers, active.ID, in.Metric)
		comparableValue = aggregate.ValueUnderCaliber(w, in.Metric, prev, in.Records)
	}
	residual := comparableValue - in.Baseline

	ex.Signals = map[string]any{"business_residual": residual}
	if hasPrev {
		ex.Signals["comparable_basis_value"] = comparableValue
	}

	if len(biz) > 0 {
		chosen := chooseBusinessEvidence(biz)
		impact := businessImpact(chosen, comparableValue)
		ex.RequiredSource = chosen.Source
		ex.EvidenceIDs = evidenceIDs(biz)
		ex.Impact = impact
		ex.Direction = direction(impact)
		ex.Status = domain.StatusSupported
		if chosen.Source == "analytics_traffic" {
			ex.Confidence, ex.Score = 0.62, 0.62
		} else {
			ex.Confidence, ex.Score = 0.88, 0.88
		}
		ex.Rationale = fmt.Sprintf(
			"业务来源证据 %s（%s，%s）命中窗口 %s：%s；按可比口径估算真实业务起伏约 %s 元。",
			chosen.EvidenceID, chosen.Source, chosen.Kind, w, chosen.Summary, amount(impact))
		return
	}

	if residual != 0 {
		ex.Status = domain.StatusSignal
		ex.Confidence, ex.Score = 0.4, 0.4
		ex.Impact = residual
		ex.Direction = direction(residual)
		ex.Rationale = fmt.Sprintf(
			"按可比口径相对基线仍有 %s 元（%s%%）的残差，符合业务起伏特征，但缺少同窗口的营销/流量来源证据。",
			amount(residual), timewin.FormatPercent(residual/in.Baseline))
		return
	}

	ex.Status = domain.StatusGap
	ex.Confidence, ex.Score = 0.15, 0.15
	ex.Impact, ex.Direction = 0, "neutral"
	ex.Rationale = fmt.Sprintf(
		"没有同时命中窗口 %s 与业务来源（marketing_calendar/analytics_traffic）的活动或流量证据，业务起伏只能作为候选。", w)
}

// chooseBusinessEvidence prefers the marketing calendar when present,
// otherwise the traffic report; both are already sorted by ID.
func chooseBusinessEvidence(biz []domain.Evidence) domain.Evidence {
	for _, e := range biz {
		if e.Source == "marketing_calendar" {
			return e
		}
	}
	return biz[0]
}

// businessImpact converts evidence weight into an estimated amount. A weight
// with abs < 1 is a relative change applied to the comparable-basis value
// and rounded to the nearest 100 yuan; otherwise the weight is an amount.
func businessImpact(e domain.Evidence, comparableValue float64) float64 {
	if math.Abs(e.Weight) < 1 && e.Weight != 0 {
		return math.Round(comparableValue*e.Weight/100) * 100
	}
	return e.Weight
}

// PrimaryCause returns the cause with the highest score; ties keep the
// earlier batch seq order.
func PrimaryCause(exps []domain.Explanation) string {
	best := exps[0]
	for _, ex := range exps[1:] {
		if ex.Score > best.Score {
			best = ex
		}
	}
	return best.Cause
}
