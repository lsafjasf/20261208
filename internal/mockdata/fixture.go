// Package mockdata provides the reproducible local scenario: a regular
// initial batch covering 2026-12-03..2026-12-07 and a late backfill batch
// for 2026-12-06 that can be re-fed repeatedly (idempotent by RecordID).
package mockdata

import (
	"time"

	"attribution/internal/domain"
)

// ScenarioNow is the fixed business clock used by the scripted demo so the
// generated evidence chain is deterministic and matches the review session.
var ScenarioNow = mustTS("2026-12-08T09:00:00+08:00")

// DataDir is the default artifact directory relative to the repo root.
const DataDir = "artifacts/attribution"

// ReportPath is the aggregated report location.
const ReportPath = "artifacts/attribution_report.json"

func mustTS(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func ts(s string) time.Time { return mustTS(s) }

// rec builds an orders_service gmv fact with separate event/ingest times.
func rec(id, status string, value float64, eventAt, ingestAt string) domain.Record {
	return domain.Record{
		RecordID:   id,
		Metric:     "gmv",
		Source:     "orders_service",
		Status:     status,
		Value:      value,
		EventTime:  ts(eventAt),
		IngestTime: ts(ingestAt),
	}
}

// Baselines are the per-window comparison baselines. The first two windows
// are normal days whose observed value equals the baseline.
func Baselines() map[string]float64 {
	return map[string]float64{
		"2026-12-03": 9800,
		"2026-12-04": 10000,
		"2026-12-05": 12000,
		"2026-12-06": 12000,
		"2026-12-07": 12000,
	}
}

// Calibers are the statistical definition versions. CAL-V2-PAID takes
// effect at event time 2026-12-07 00:00 (+08:00).
func Calibers() []domain.Caliber {
	return []domain.Caliber{
		{
			ID: "CAL-V1-CREATED", Seq: 1, Version: 1, Metric: "gmv",
			Name:          "口径 v1：下单金额（含取消单）",
			EffectiveFrom: ts("2026-12-01T00:00:00+08:00"),
			Description:   "按订单创建事件汇总全部下单金额，取消单不剔除；2026-12-07 之前生效。",
			Source:        "caliber_registry",
		},
		{
			ID: "CAL-V2-PAID", Seq: 2, Version: 2, Metric: "gmv",
			Name:            "口径 v2：已支付结算金额",
			EffectiveFrom:   ts("2026-12-07T00:00:00+08:00"),
			IncludeStatuses: []string{"paid"},
			Description:     "仅统计 status=paid 的已支付订单，取消单剔除；自 2026-12-07 00:00（事件时间）起生效。",
			Source:          "caliber_registry",
		},
	}
}

// InitialEvidence is the evidence already available when the regular
// initial batch is explained: campaign calendar, caliber notice, traffic
// report, the ops manual note and the regular nightly receipt. The late
// ingest receipt arrives later with the backfill batch (see
// LateReceiptEvidence) and must not be visible to the first-run explanations.
func InitialEvidence() []domain.Evidence {
	return []domain.Evidence{
		{
			EvidenceID: "EV-CAMP-1205", Kind: "campaign_calendar", Source: "marketing_calendar",
			WindowID: "2026-12-05", OccurredAt: ts("2026-12-04T18:00:00+08:00"), IngestedAt: ScenarioNow,
			Title:   "双十二预热场活动日历（仅 12-05）",
			Summary: "营销日历登记：2026-12-05 全天预热秒杀并追加投放，实际成交超出预测；活动不跨到 12-06。",
			RefIDs:  []string{"CAMP-W1205"}, Weight: 4000,
		},
		{
			EvidenceID: "EV-CAL-NOTICE-1207", Kind: "caliber_change_notice", Source: "caliber_registry",
			WindowID: "2026-12-07", OccurredAt: ts("2026-12-06T18:00:00+08:00"), IngestedAt: ScenarioNow,
			Title:   "gmv 统计口径切换通知 CAL-V2-PAID",
			Summary: "自 2026-12-07 00:00（事件时间）起，gmv 由下单金额（含取消）切换为已支付结算金额，取消单不再计入；跨期归因必须做口径桥接。",
			RefIDs:  []string{"CAL-V2-PAID", "CAL-NOTICE-20261207"},
		},
		{
			EvidenceID: "EV-TRAFFIC-1207", Kind: "traffic_report", Source: "analytics_traffic",
			WindowID: "2026-12-07", OccurredAt: ts("2026-12-08T07:30:00+08:00"), IngestedAt: ScenarioNow,
			Title:   "2026-12-07 流量日报",
			Summary: "周一 UV 环比 -7%、转化率持平，预热活动结束后流量自然回落，业务侧小幅走弱但无异常事件。",
			Weight:  -0.07,
		},
		{
			EvidenceID: "EV-MANUAL-1206", Kind: "manual_note", Source: "ops_manual",
			WindowID: "2026-12-06", OccurredAt: ts("2026-12-07T10:00:00+08:00"), IngestedAt: ScenarioNow,
			Title:   "值班备注：12-06 晚订单同步疑似延迟",
			Summary: "人工备注怀疑 12-06 晚间订单同步延迟，但尚未取得入库流水线回执；来源为人工备注，不能替代流水线证据。",
			RefIDs:  []string{"NOTE-OPS-1206"},
		},
		{
			EvidenceID: "EV-INGEST-RECEIPT-1207", Kind: "ingest_receipt", Source: "ingest_pipeline",
			WindowID: "2026-12-07", OccurredAt: ts("2026-12-08T02:00:00+08:00"), IngestedAt: ScenarioNow,
			Title:   "夜间批次 B-INIT-20261208 入库回执",
			Summary: "常规批次入库成功，覆盖事件窗口 2026-12-03 至 2026-12-07，共 28 条事实记录；该回执对应 12-07 窗口，不能用于 12-06 的迟到归因。",
			RefIDs:  []string{"B-INIT-20261208"},
		},
	}
}

// LateReceiptEvidence is the late backfill receipt registered together with
// B-LATE-20261206. It is the qualifying evidence for the 2026-12-06
// late_data confirmation.
func LateReceiptEvidence() domain.Evidence {
	return domain.Evidence{
		EvidenceID: "EV-LATE-RECEIPT-1206", Kind: "late_ingest_receipt", Source: "ingest_pipeline",
		WindowID: "2026-12-06", OccurredAt: ts("2026-12-08T08:30:00+08:00"), IngestedAt: ScenarioNow,
		Title:   "2026-12-06 迟到记录入库回执",
		Summary: "同步分片 shard-orders-06 恢复，补入 4 条事件时间属于 2026-12-06 的订单，合计 4800 元；入库时间 2026-12-08 08:30，晚于窗口截止宽限。",
		RefIDs:  []string{"B-LATE-20261206", "R-20261206-07", "R-20261206-08", "R-20261206-09", "R-20261206-10"},
		Weight:  4800,
	}
}

// Evidence returns the full catalog (initial evidence plus the late receipt).
func Evidence() []domain.Evidence {
	all := InitialEvidence()
	return append(all, LateReceiptEvidence())
}
