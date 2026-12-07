package scenario

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"freshnesssync/internal/artifact"
	"freshnesssync/internal/freshsync"
)

type Options struct {
	Dir            string
	FailureDelay   time.Duration
	FailureTimeout time.Duration
	RetryDelay     time.Duration
	RetryTimeout   time.Duration
}

func DefaultOptions(directory string) Options {
	if directory == "" {
		directory = "artifacts"
	}
	return Options{
		Dir:            directory,
		FailureDelay:   80 * time.Millisecond,
		FailureTimeout: 20 * time.Millisecond,
		RetryDelay:     5 * time.Millisecond,
		RetryTimeout:   100 * time.Millisecond,
	}
}

type Result struct {
	Directory           string
	Timeline            Timeline
	StaleReport         freshsync.Report
	AfterSyncReport     freshsync.Report
	PendingReport       freshsync.Report
	FinalReport         freshsync.Report
	Receipts            []freshsync.SyncReceipt
	FailedReceipts      []freshsync.SyncReceipt
	WrittenFiles        []string
	RecoveryReceipt     freshsync.SyncReceipt
	RequiredDownstreams []string
}

type RunSummary struct {
	Schema                  string                  `json:"schema"`
	GeneratedAt             time.Time               `json:"generatedAt"`
	Scenario                string                  `json:"scenario"`
	ArtifactDirectory       string                  `json:"artifactDirectory"`
	Timeline                Timeline                `json:"timeline"`
	StaleSourceIDs          []string                `json:"staleSourceIds"`
	StaleDownstreamIDs      []string                `json:"staleDownstreamIds"`
	FailedReceiptIDs        []string                `json:"failedReceiptIds"`
	FailureReasons          []string                `json:"failureReasons"`
	RecoveryReceiptID       string                  `json:"recoveryReceiptId"`
	AddedRecordIDs          []string                `json:"addedRecordIds"`
	ChangedRecordIDs        []string                `json:"changedRecordIds"`
	PreservedRecordIDs      []string                `json:"preservedRecordIds"`
	PendingDelayedObjectIDs []string                `json:"pendingDelayedObjectIds"`
	FinalSummary            freshsync.ReportSummary `json:"finalSummary"`
	WrittenFiles            []string                `json:"writtenFiles"`
}

func Run(ctx context.Context, options Options) (*Result, error) {
	options = normalizeOptions(options)
	store, fetcher, timeline := BuildFixture()

	staleReport := freshsync.Evaluate(store, timeline.Stale, "freshness_threshold_triggered")

	recoveredPayload := freshsync.FetchPayload{
		SourceID:    SalesSourceID,
		PublishedAt: timeline.Recovery,
		Revision:    2,
		Records:     RecoveredSalesRecords(timeline.Recovery),
	}
	fetcher.SetPayload(recoveredPayload)
	fetcher.SetDelay(SalesSourceID, options.FailureDelay)

	failedReceipt := store.SyncSource(ctx, fetcher, SalesSourceID, freshsync.SyncOptions{
		EventID: RecoveryEventID, Attempt: 1, Timeout: options.FailureTimeout, StartedAt: timeline.Attempt1,
	})
	if failedReceipt.Status != freshsync.ReceiptFailed {
		return nil, fmt.Errorf("expected delayed source attempt to fail, got status %s", failedReceipt.Status)
	}

	inventoryReceipt := store.SyncSource(ctx, fetcher, InventorySourceID, freshsync.SyncOptions{
		EventID: RecoveryEventID, Attempt: 1, Timeout: options.RetryTimeout, StartedAt: timeline.Attempt1.Add(100 * time.Millisecond),
	})
	if inventoryReceipt.Status != freshsync.ReceiptSucceeded {
		return nil, fmt.Errorf("inventory source sync failed: %s", inventoryReceipt.Error)
	}

	fetcher.SetDelay(SalesSourceID, options.RetryDelay)
	recoveryReceipt := store.SyncSource(ctx, fetcher, SalesSourceID, freshsync.SyncOptions{
		EventID: RecoveryEventID, Attempt: 2, Timeout: options.RetryTimeout, StartedAt: timeline.Attempt2,
	})
	if recoveryReceipt.Status != freshsync.ReceiptSucceeded {
		return nil, fmt.Errorf("recovery sync failed: %s", recoveryReceipt.Error)
	}

	required := store.MarkRefreshRequired(SalesSourceID, timeline.Attempt2.Add(5*time.Second))
	afterSyncReport := freshsync.Evaluate(store, timeline.AfterSync, "recovery_source_synced_downstream_pending")

	if err := confirmImmediate(store, ChartSalesID, timeline.ChartAction, timeline.ChartAction.Add(10*time.Second),
		"林岚（图表负责人）", recoveryReceipt.ID, "逐版本核对 GMV 趋势图已使用 revision 2 修正值"); err != nil {
		return nil, err
	}
	if err := confirmImmediate(store, QASalesID, timeline.QAAction, timeline.QAAction.Add(10*time.Second),
		"周屿（问答负责人）", recoveryReceipt.ID, "核对销售问答索引已切换到新增退款与修正 GMV"); err != nil {
		return nil, err
	}

	if _, err := store.ScheduleRefresh(CronSalesID, timeline.CronSchedule, timeline.CronDue.Sub(timeline.CronSchedule)); err != nil {
		return nil, err
	}
	pendingReport := freshsync.Evaluate(store, timeline.PendingCheck, "delayed_refresh_scheduled_confirmation_pending")

	if _, err := store.ExecuteRefresh(CronSalesID, timeline.CronDue, recoveryReceipt.ID); err != nil {
		return nil, err
	}
	if _, err := store.ConfirmRefresh(CronSalesID, timeline.Final, "陈昼（定时任务负责人）", recoveryReceipt.ID,
		"延迟调度到期后完成投递，并由定时任务负责人逐一确认"); err != nil {
		return nil, err
	}

	finalReport := freshsync.Evaluate(store, timeline.Final, "downstream_confirmations_complete")
	if !finalReport.Summary.OverallSyncComplete {
		return nil, fmt.Errorf("final synchronization is not complete: %+v", finalReport.Summary)
	}

	failedReceipts := filterFailedReceipts(store.Receipts)
	files := buildFiles(options.Dir, staleReport, afterSyncReport, pendingReport, finalReport, store, failedReceipts)
	writtenFiles, err := artifact.WriteFiles(options.Dir, files)
	if err != nil {
		return nil, err
	}

	summaryPath := filepath.Join(options.Dir, "run_summary.json")
	allWrittenFiles := append(append(make([]string, 0, len(writtenFiles)+1), writtenFiles...), summaryPath)
	summary := buildSummary(options.Dir, timeline, staleReport, pendingReport, finalReport, failedReceipts, recoveryReceipt, required, allWrittenFiles)
	if err := artifact.WriteJSON(summaryPath, summary); err != nil {
		return nil, err
	}

	return &Result{
		Directory:           options.Dir,
		Timeline:            timeline,
		StaleReport:         staleReport,
		AfterSyncReport:     afterSyncReport,
		PendingReport:       pendingReport,
		FinalReport:         finalReport,
		Receipts:            store.Receipts,
		FailedReceipts:      failedReceipts,
		WrittenFiles:        allWrittenFiles,
		RecoveryReceipt:     recoveryReceipt,
		RequiredDownstreams: required,
	}, nil
}

func normalizeOptions(options Options) Options {
	defaults := DefaultOptions(options.Dir)
	if options.Dir == "" {
		options.Dir = defaults.Dir
	}
	if options.FailureDelay == 0 {
		options.FailureDelay = defaults.FailureDelay
	}
	if options.FailureTimeout == 0 {
		options.FailureTimeout = defaults.FailureTimeout
	}
	if options.RetryDelay == 0 {
		options.RetryDelay = defaults.RetryDelay
	}
	if options.RetryTimeout == 0 {
		options.RetryTimeout = defaults.RetryTimeout
	}
	return options
}

func confirmImmediate(store *freshsync.Store, id string, actionAt, confirmedAt time.Time, operator, receiptID, note string) error {
	if _, err := store.ScheduleRefresh(id, actionAt, 0); err != nil {
		return err
	}
	if _, err := store.ExecuteRefresh(id, actionAt, receiptID); err != nil {
		return err
	}
	_, err := store.ConfirmRefresh(id, confirmedAt, operator, receiptID, note)
	return err
}

func filterFailedReceipts(receipts []freshsync.SyncReceipt) []freshsync.SyncReceipt {
	failures := make([]freshsync.SyncReceipt, 0)
	for _, receipt := range receipts {
		if receipt.Status == freshsync.ReceiptFailed {
			failures = append(failures, receipt)
		}
	}
	return failures
}

func buildFiles(
	directory string,
	staleReport, afterSyncReport, pendingReport, finalReport freshsync.Report,
	store *freshsync.Store,
	failedReceipts []freshsync.SyncReceipt,
) map[string]any {
	_ = directory
	return map[string]any{
		"freshness_stale.json":                staleReport,
		"freshness_after_source_sync.json":    afterSyncReport,
		"freshness_pending_confirmation.json": pendingReport,
		"freshness_final.json":                finalReport,
		"freshness_report.json":               finalReport,
		"sync_receipts.json":                  map[string]any{"receipts": store.Receipts},
		"sync_failures.json":                  map[string]any{"failures": failedReceipts},
		"downstream_objects.json":             map[string]any{"downstreamObjects": store.SortedDownstreams()},
		"confirmations.json":                  map[string]any{"confirmations": store.Confirmations},
		"snapshots.json":                      map[string]any{"sources": store.SortedSources()},
	}
}

func buildSummary(
	directory string,
	timeline Timeline,
	staleReport, pendingReport freshsync.Report,
	finalReport freshsync.Report,
	failedReceipts []freshsync.SyncReceipt,
	recoveryReceipt freshsync.SyncReceipt,
	required []string,
	writtenFiles []string,
) RunSummary {
	staleSources := make([]string, 0)
	staleDownstreams := make([]string, 0)
	failedIDs := make([]string, 0, len(failedReceipts))
	failureReasons := make([]string, 0, len(failedReceipts))
	pendingIDs := make([]string, 0)
	for _, source := range staleReport.Sources {
		if source.Stale {
			staleSources = append(staleSources, source.ID)
		}
	}
	for _, downstream := range staleReport.DownstreamObjects {
		if downstream.Stale {
			staleDownstreams = append(staleDownstreams, downstream.ID)
		}
	}
	for _, receipt := range failedReceipts {
		failedIDs = append(failedIDs, receipt.ID)
		failureReasons = append(failureReasons, receipt.ID+": "+receipt.Error)
	}
	for _, downstream := range pendingReport.DownstreamObjects {
		if !downstream.SyncComplete {
			pendingIDs = append(pendingIDs, downstream.ID)
		}
	}
	return RunSummary{
		Schema:                  "freshness-sync-run/v1",
		GeneratedAt:             timeline.Final,
		Scenario:                "slow-source-freshness-recovery",
		ArtifactDirectory:       directory,
		Timeline:                timeline,
		StaleSourceIDs:          staleSources,
		StaleDownstreamIDs:      staleDownstreams,
		FailedReceiptIDs:        failedIDs,
		FailureReasons:          failureReasons,
		RecoveryReceiptID:       recoveryReceipt.ID,
		AddedRecordIDs:          recoveryReceipt.AddedRecordIDs,
		ChangedRecordIDs:        recoveryReceipt.ChangedRecordIDs,
		PreservedRecordIDs:      recoveryReceipt.PreservedRecordIDs,
		PendingDelayedObjectIDs: pendingIDs,
		FinalSummary:            finalReport.Summary,
		WrittenFiles:            append(make([]string, 0, len(writtenFiles)), writtenFiles...),
	}
}
