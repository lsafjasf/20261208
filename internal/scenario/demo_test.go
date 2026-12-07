package scenario_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"freshnesssync/internal/freshsync"
	"freshnesssync/internal/scenario"
)

func TestRunScenarioWritesCompleteTraceAndJSONArtifacts(t *testing.T) {
	directory := t.TempDir()
	result, err := scenario.Run(context.Background(), scenario.DefaultOptions(directory))
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if !result.FinalReport.Summary.OverallSyncComplete {
		t.Fatalf("final report is not complete: %+v", result.FinalReport.Summary)
	}
	if result.FinalReport.Summary.CompleteDownstreamCount != 6 {
		t.Fatalf("complete downstream count = %d, want 6", result.FinalReport.Summary.CompleteDownstreamCount)
	}
	if len(result.FailedReceipts) != 1 || result.FailedReceipts[0].Error == "" {
		t.Fatalf("expected one failed receipt with reason, got %+v", result.FailedReceipts)
	}
	if result.RecoveryReceipt.AddedRecordIDs[0] != "rec_sales_refund_daily" ||
		result.RecoveryReceipt.ChangedRecordIDs[0] != "rec_sales_gmv_daily" ||
		len(result.RecoveryReceipt.PreservedRecordIDs) != 1 {
		t.Fatalf("unexpected incremental receipt: %+v", result.RecoveryReceipt)
	}
	if result.PendingReport.Summary.AwaitingDownstreamCount != 1 {
		t.Fatalf("pending report should have exactly one delayed object: %+v", result.PendingReport.Summary)
	}

	var pendingCron *freshsync.DownstreamReport
	for i := range result.PendingReport.DownstreamObjects {
		item := &result.PendingReport.DownstreamObjects[i]
		if item.ID == scenario.CronSalesID {
			pendingCron = item
		}
	}
	if pendingCron == nil {
		t.Fatal("pending report missing sales cron object")
	}
	if pendingCron.RefreshStatus != freshsync.RefreshScheduled || pendingCron.SyncComplete || !pendingCron.Stale {
		t.Fatalf("delayed cron must remain stale and incomplete: %+v", pendingCron)
	}

	requiredFiles := []string{
		"freshness_stale.json",
		"freshness_after_source_sync.json",
		"freshness_pending_confirmation.json",
		"freshness_final.json",
		"freshness_report.json",
		"sync_receipts.json",
		"sync_failures.json",
		"downstream_objects.json",
		"confirmations.json",
		"snapshots.json",
		"run_summary.json",
	}
	for _, name := range requiredFiles {
		path := filepath.Join(directory, name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		var value any
		if err := json.Unmarshal(data, &value); err != nil {
			t.Fatalf("%s is not valid JSON: %v", name, err)
		}
	}

	var downstreamFile struct {
		DownstreamObjects []freshsync.DownstreamState `json:"downstreamObjects"`
	}
	readJSONFile(t, filepath.Join(directory, "downstream_objects.json"), &downstreamFile)
	kinds := make(map[freshsync.DownstreamKind]int)
	confirmed := 0
	for _, downstream := range downstreamFile.DownstreamObjects {
		kinds[downstream.Kind]++
		if downstream.RefreshStatus == freshsync.RefreshConfirmed && downstream.Confirmation != nil {
			confirmed++
		}
	}
	if kinds[freshsync.KindChart] != 2 || kinds[freshsync.KindQA] != 2 || kinds[freshsync.KindCron] != 2 {
		t.Fatalf("downstream kinds = %v, want 2 charts, 2 QA, 2 cron jobs", kinds)
	}
	if confirmed != 6 {
		t.Fatalf("confirmed downstream objects = %d, want 6", confirmed)
	}

	var receiptsFile struct {
		Receipts []freshsync.SyncReceipt `json:"receipts"`
	}
	readJSONFile(t, filepath.Join(directory, "sync_receipts.json"), &receiptsFile)
	failedWithReason := 0
	for _, receipt := range receiptsFile.Receipts {
		if receipt.Status == freshsync.ReceiptFailed && receipt.Error != "" {
			failedWithReason++
		}
	}
	if failedWithReason != 1 {
		t.Fatalf("receipts file should retain one failed reason, got %d", failedWithReason)
	}

	var snapshotsFile struct {
		Sources []freshsync.SourceState `json:"sources"`
	}
	readJSONFile(t, filepath.Join(directory, "snapshots.json"), &snapshotsFile)
	var sales *freshsync.SourceState
	for i := range snapshotsFile.Sources {
		if snapshotsFile.Sources[i].Spec.ID == scenario.SalesSourceID {
			sales = &snapshotsFile.Sources[i]
		}
	}
	if sales == nil {
		t.Fatal("snapshots file missing sales source")
	}
	if sales.SnapshotRevision != 2 || len(sales.Snapshot) != 4 {
		t.Fatalf("sales snapshot revision=%d records=%d, want revision 2 and 4 preserved/merged records", sales.SnapshotRevision, len(sales.Snapshot))
	}
	if _, ok := sales.Snapshot["rec_sales_legacy_channel"]; !ok {
		t.Fatal("recovery merge cleared or omitted original legacy snapshot record")
	}
	if sales.Snapshot["rec_sales_gmv_daily"].Version != 2 {
		t.Fatal("changed GMV record was not updated in snapshot")
	}
}

func readJSONFile(t *testing.T, path string, target any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatalf("unmarshal %s: %v", path, err)
	}
}
