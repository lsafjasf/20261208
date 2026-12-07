package scenario

import (
	"time"

	"freshnesssync/internal/freshsync"
)

const (
	SalesSourceID     = "src_sales_metrics"
	InventorySourceID = "src_inventory_events"

	ChartSalesID     = "ds_chart_sales_trend"
	QASalesID        = "ds_qa_sales_advisor"
	CronSalesID      = "ds_cron_sales_daily"
	ChartInventoryID = "ds_chart_inventory_heat"
	QAInventoryID    = "ds_qa_inventory_copilot"
	CronInventoryID  = "ds_cron_inventory_reconcile"

	RecoveryEventID = "evt_recovery_20261208_0812"
)

type Timeline struct {
	T0           time.Time
	Stale        time.Time
	Recovery     time.Time
	Attempt1     time.Time
	Attempt2     time.Time
	AfterSync    time.Time
	ChartAction  time.Time
	QAAction     time.Time
	PendingCheck time.Time
	CronSchedule time.Time
	CronDue      time.Time
	Final        time.Time
}

func DefaultTimeline() Timeline {
	location := time.FixedZone("Asia/Shanghai", 8*60*60)
	t0 := time.Date(2026, 12, 8, 8, 0, 0, 0, location)
	return Timeline{
		T0:           t0,
		Stale:        t0.Add(11 * time.Minute),
		Recovery:     t0.Add(12 * time.Minute),
		Attempt1:     t0.Add(12*time.Minute + 5*time.Second),
		Attempt2:     t0.Add(12*time.Minute + 20*time.Second),
		AfterSync:    t0.Add(12*time.Minute + 30*time.Second),
		ChartAction:  t0.Add(13 * time.Minute),
		QAAction:     t0.Add(13*time.Minute + 30*time.Second),
		PendingCheck: t0.Add(14 * time.Minute),
		CronSchedule: t0.Add(12*time.Minute + 40*time.Second),
		CronDue:      t0.Add(15 * time.Minute),
		Final:        t0.Add(15*time.Minute + 30*time.Second),
	}
}

func SalesRecordsV1(now time.Time) []freshsync.Record {
	return []freshsync.Record{
		{
			ID:        "rec_sales_gmv_daily",
			Version:   1,
			UpdatedAt: now.Add(-2 * time.Minute),
			Value:     1284500,
			Label:     "GMV 日额",
			Checksum:  "gmv-daily-v1",
		},
		{
			ID:        "rec_sales_order_count",
			Version:   1,
			UpdatedAt: now.Add(-2 * time.Minute),
			Value:     48213,
			Label:     "订单数",
			Checksum:  "order-count-v1",
		},
		{
			ID:        "rec_sales_legacy_channel",
			Version:   1,
			UpdatedAt: now.Add(-30 * time.Minute),
			Value:     8421,
			Label:     "旧渠道统计（原快照保留）",
			Checksum:  "legacy-channel-v1",
		},
	}
}

func RecoveredSalesRecords(now time.Time) []freshsync.Record {
	return []freshsync.Record{
		{
			ID:        "rec_sales_gmv_daily",
			Version:   2,
			UpdatedAt: now,
			Value:     1329800,
			Label:     "GMV 日额（含迟到结算修正）",
			Checksum:  "gmv-daily-v2-corrected",
		},
		{
			ID:        "rec_sales_order_count",
			Version:   1,
			UpdatedAt: now.Add(-2 * time.Minute),
			Value:     48213,
			Label:     "订单数",
			Checksum:  "order-count-v1",
		},
		{
			ID:        "rec_sales_refund_daily",
			Version:   1,
			UpdatedAt: now,
			Value:     12680,
			Label:     "退款金额",
			Checksum:  "refund-daily-v1",
		},
	}
}

func InventoryRecords(now time.Time) []freshsync.Record {
	return []freshsync.Record{
		{ID: "rec_inventory_sku", Version: 1, UpdatedAt: now.Add(-time.Minute), Value: 1842, Label: "可售 SKU", Checksum: "inventory-sku-v1"},
		{ID: "rec_inbound_event", Version: 1, UpdatedAt: now.Add(-time.Minute), Value: 37, Label: "入库事件", Checksum: "inbound-event-v1"},
	}
}

func BuildFixture() (*freshsync.Store, *freshsync.MockFetcher, Timeline) {
	timeline := DefaultTimeline()
	salesPayload := freshsync.FetchPayload{
		SourceID:    SalesSourceID,
		PublishedAt: timeline.T0,
		Revision:    1,
		Records:     SalesRecordsV1(timeline.T0),
	}
	inventoryPayload := freshsync.FetchPayload{
		SourceID:    InventorySourceID,
		PublishedAt: timeline.T0,
		Revision:    1,
		Records:     InventoryRecords(timeline.T0),
	}
	fetcher := freshsync.NewMockFetcher(salesPayload, inventoryPayload)
	store := freshsync.NewStore()

	store.Sources[SalesSourceID] = &freshsync.SourceState{
		Spec: freshsync.SourceSpec{
			ID: SalesSourceID, Name: "销售指标源", Kind: "business_metrics", ThresholdSeconds: 600,
		},
		LastPublishedAt:  timeline.T0,
		SnapshotRevision: 1,
		Snapshot:         recordMap(salesPayload.Records),
	}
	store.Sources[InventorySourceID] = &freshsync.SourceState{
		Spec: freshsync.SourceSpec{
			ID: InventorySourceID, Name: "库存事件源", Kind: "inventory_events", ThresholdSeconds: 3600,
		},
		LastPublishedAt:  timeline.T0,
		SnapshotRevision: 1,
		Snapshot:         recordMap(inventoryPayload.Records),
	}

	store.Receipts = append(store.Receipts,
		initialReceipt(SalesSourceID, timeline.T0, salesPayload.Records),
		initialReceipt(InventorySourceID, timeline.T0, inventoryPayload.Records),
	)

	addConfirmedDownstream(store, ChartSalesID, "销售 GMV 趋势图", freshsync.KindChart, SalesSourceID, timeline.T0.Add(30*time.Second), timeline.T0.Add(40*time.Second), "rcpt_src_sales_metrics_initial", salesPayload.Records, "图表初始副本已核对")
	addConfirmedDownstream(store, QASalesID, "销售经营问答", freshsync.KindQA, SalesSourceID, timeline.T0.Add(31*time.Second), timeline.T0.Add(41*time.Second), "rcpt_src_sales_metrics_initial", salesPayload.Records, "问答索引初始副本已核对")
	addConfirmedDownstream(store, CronSalesID, "销售日报定时任务", freshsync.KindCron, SalesSourceID, timeline.T0.Add(32*time.Second), timeline.T0.Add(42*time.Second), "rcpt_src_sales_metrics_initial", salesPayload.Records, "定时任务初始快照已核对")
	addConfirmedDownstream(store, ChartInventoryID, "库存热度图", freshsync.KindChart, InventorySourceID, timeline.T0.Add(33*time.Second), timeline.T0.Add(43*time.Second), "rcpt_src_inventory_events_initial", inventoryPayload.Records, "库存图表初始副本已核对")
	addConfirmedDownstream(store, QAInventoryID, "库存 Copilot 问答", freshsync.KindQA, InventorySourceID, timeline.T0.Add(34*time.Second), timeline.T0.Add(44*time.Second), "rcpt_src_inventory_events_initial", inventoryPayload.Records, "库存问答初始副本已核对")
	addConfirmedDownstream(store, CronInventoryID, "库存对账定时任务", freshsync.KindCron, InventorySourceID, timeline.T0.Add(35*time.Second), timeline.T0.Add(45*time.Second), "rcpt_src_inventory_events_initial", inventoryPayload.Records, "库存任务初始快照已核对")

	return store, fetcher, timeline
}

func recordMap(records []freshsync.Record) map[string]freshsync.Record {
	result := make(map[string]freshsync.Record, len(records))
	for _, record := range records {
		result[record.ID] = record
	}
	return result
}

func versionMap(records []freshsync.Record) map[string]int64 {
	result := make(map[string]int64, len(records))
	for _, record := range records {
		result[record.ID] = record.Version
	}
	return result
}

func initialReceipt(sourceID string, at time.Time, records []freshsync.Record) freshsync.SyncReceipt {
	ids := make([]string, 0, len(records))
	for _, record := range records {
		ids = append(ids, record.ID)
	}
	return freshsync.SyncReceipt{
		ID:                   "rcpt_" + sourceID + "_initial",
		EventID:              "evt_initial_snapshot",
		Attempt:              0,
		SourceID:             sourceID,
		StartedAt:            at,
		FinishedAt:           at.Add(time.Second),
		DurationMilliseconds: 1000,
		Status:               freshsync.ReceiptSucceeded,
		Mode:                 "initial_snapshot",
		TimeoutMilliseconds:  5000,
		AddedRecordIDs:       ids,
		ChangedRecordIDs:     []string{},
		UnchangedRecordIDs:   []string{},
		PreservedRecordIDs:   []string{},
		SnapshotRevision:     1,
	}
}

func addConfirmedDownstream(
	store *freshsync.Store,
	id string,
	name string,
	kind freshsync.DownstreamKind,
	sourceID string,
	heldAt time.Time,
	confirmedAt time.Time,
	receiptID string,
	records []freshsync.Record,
	note string,
) {
	downstream := freshsync.NewDownstreamState(id, name, kind, sourceID, heldAt, 1, versionMap(records))
	confirmation := freshsync.Confirmation{
		ID:                 "conf_" + id + "_initial",
		DownstreamID:       id,
		SourceID:           sourceID,
		ConfirmedAt:        confirmedAt,
		Operator:           "platform-sync-bot",
		ReceiptID:          receiptID,
		FromRevision:       0,
		ToRevision:         1,
		HeldRecordVersions: versionMap(records),
		Note:               note,
	}
	downstream.Confirmation = &confirmation
	store.Downstreams[id] = downstream
	store.Confirmations = append(store.Confirmations, confirmation)
}
