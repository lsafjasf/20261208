package service

import (
	"os"
	"time"

	"attribution/internal/domain"
	"attribution/internal/mockdata"
	"attribution/internal/store"
)

// DemoResult summarizes a scripted canonical replay.
type DemoResult struct {
	Store      *domain.Store
	Report     domain.Report
	Deliveries []domain.Delivery
	Runs       []*domain.Run
	Confirms   []*domain.Confirmation
}

// RunDemo rebuilds the canonical scenario from scratch under dataDir and
// writes every JSON artifact plus the aggregated report. The directory is
// reset first so the scripted sequence is fully reproducible; domain
// immutability (old snapshots/runs never overwritten) holds within a replay
// and across stateful CLI invocations.
func RunDemo(dataDir, reportPath string, now time.Time) (*DemoResult, error) {
	if err := os.RemoveAll(dataDir); err != nil {
		return nil, err
	}
	st := store.New(now)
	st.Baselines = mockdata.Baselines()
	st.Calibers = mockdata.Calibers()
	// Only the initial evidence set exists before the first explanations;
	// the late receipt is registered when B-LATE-20261206 is ingested.
	st.Evidence = mockdata.InitialEvidence()

	svc, err := New(dataDir, st)
	if err != nil {
		return nil, err
	}
	svc.Now = func() time.Time { return now }
	defer svc.Close()

	result := &DemoResult{Store: st}

	// Delivery 1: regular initial batch (28 records, windows 12-03..12-07).
	// Ingest recomputes SNAP-0001..SNAP-0005 in event-window order.
	d1, err := svc.Ingest(mockdata.InitialBatch(), now)
	if err != nil {
		return nil, err
	}
	result.Deliveries = append(result.Deliveries, d1.Delivery)

	// First ordered explanations for the three anomaly windows, in case order.
	for _, w := range []string{"2026-12-05", "2026-12-06", "2026-12-07"} {
		run, _, err := svc.ExplainWindow(ExplainOptions{
			WindowID: w, Phase: domain.PhaseInitial, TriggerBatchID: "B-INIT-20261208", At: now,
		})
		if err != nil {
			return nil, err
		}
		result.Runs = append(result.Runs, run)
	}

	// CONF-0001: 12-05 business fluctuation fixed by the campaign calendar.
	conf1, _, err := svc.Confirm(ConfirmOptions{
		CaseID: domain.CaseID("2026-12-05", defaultMetric), Cause: domain.CauseBusiness,
		EvidenceIDs: []string{"EV-CAMP-1205"}, Reviewer: "analyst.lin",
		Note: "活动日历与 +33% 抬升一致，固定为真实业务起伏", At: now,
	})
	if err != nil {
		return nil, err
	}
	result.Confirms = append(result.Confirms, conf1)

	// CONF-0002: 12-06 late-data attempt with a wrong-source manual note and
	// a wrong-window receipt -> gate rejects, case returns to pending.
	conf2, _, err := svc.Confirm(ConfirmOptions{
		CaseID: domain.CaseID("2026-12-06", defaultMetric), Cause: domain.CauseLateData,
		EvidenceIDs: []string{"EV-MANUAL-1206", "EV-INGEST-RECEIPT-1207"},
		Reviewer:    "analyst.lin", Note: "仅凭人工备注和另一窗口回执尝试固定迟到原因", At: now,
	})
	if err != nil {
		return nil, err
	}
	result.Confirms = append(result.Confirms, conf2)

	// Delivery 2: the late backfill batch (4 records + matching receipt).
	// Only window 2026-12-06 is recomputed -> SNAP-0006; SNAP-0004 stays.
	d2, err := svc.Ingest(mockdata.LateBatch(), now)
	if err != nil {
		return nil, err
	}
	result.Deliveries = append(result.Deliveries, d2.Delivery)

	// RUN-0004: re-explain 12-06 side by side with RUN-0002.
	run4, _, err := svc.ExplainWindow(ExplainOptions{
		WindowID: "2026-12-06", Phase: domain.PhaseBackfill, TriggerBatchID: "B-LATE-20261206", At: now,
	})
	if err != nil {
		return nil, err
	}
	result.Runs = append(result.Runs, run4)

	// Delivery 3: same late batch re-fed -> all four records are duplicates.
	d3, err := svc.Ingest(mockdata.LateBatch(), now)
	if err != nil {
		return nil, err
	}
	result.Deliveries = append(result.Deliveries, d3.Delivery)

	// CONF-0003: re-confirmation with the window+source matching receipt.
	conf3, _, err := svc.Confirm(ConfirmOptions{
		CaseID: domain.CaseID("2026-12-06", defaultMetric), Cause: domain.CauseLateData,
		EvidenceIDs: []string{"EV-LATE-RECEIPT-1206"}, Reviewer: "analyst.lin",
		Note: "迟到回执同时命中 2026-12-06 与 ingest_pipeline，重新确认固定迟到数据", At: now,
	})
	if err != nil {
		return nil, err
	}
	result.Confirms = append(result.Confirms, conf3)

	// CONF-0004: 12-07 caliber adjustment fixed by the registry notice.
	conf4, _, err := svc.Confirm(ConfirmOptions{
		CaseID: domain.CaseID("2026-12-07", defaultMetric), Cause: domain.CauseCaliberAdjust,
		EvidenceIDs: []string{"EV-CAL-NOTICE-1207"}, Reviewer: "analyst.zhou",
		Note: "口径通知与 v1/v2 桥接差额 -2400 一致，固定为统计口径调整", At: now,
	})
	if err != nil {
		return nil, err
	}
	result.Confirms = append(result.Confirms, conf4)

	if _, err := svc.WriteComparisons(); err != nil {
		return nil, err
	}
	if err := svc.WriteReport(reportPath, dataDir, now); err != nil {
		return nil, err
	}
	result.Report = svc.BuildReport(dataDir, now)
	return result, nil
}
