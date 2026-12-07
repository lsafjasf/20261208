package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"attribution/internal/domain"
	"attribution/internal/mockdata"
	"attribution/internal/store"
)

var fixedNow = time.Date(2026, 12, 8, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))

func runDemoInTemp(t *testing.T) (string, string, *DemoResult) {
	t.Helper()
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "attribution")
	reportPath := filepath.Join(dir, "attribution_report.json")
	res, err := RunDemo(dataDir, reportPath, fixedNow)
	if err != nil {
		t.Fatalf("RunDemo: %v", err)
	}
	return dataDir, reportPath, res
}

func TestRunDemoCanonicalCountsAndFiles(t *testing.T) {
	dataDir, reportPath, res := runDemoInTemp(t)

	wantCounts := domain.ReportCounts{
		Batches: 2, Deliveries: 3, Records: 32, Snapshots: 6, Runs: 4,
		Confirmations: 4, Cases: 3, ConfirmedCases: 3, PendingReviewCases: 0,
	}
	if res.Report.Counts != wantCounts {
		t.Fatalf("counts = %+v\nwant %+v", res.Report.Counts, wantCounts)
	}

	required := []string{
		"store.json",
		"snapshots/SNAP-0001_2026-12-03.json",
		"snapshots/SNAP-0002_2026-12-04.json",
		"snapshots/SNAP-0003_2026-12-05.json",
		"snapshots/SNAP-0004_2026-12-06.json",
		"snapshots/SNAP-0005_2026-12-07.json",
		"snapshots/SNAP-0006_2026-12-06.json",
		"explanations/RUN-0001_2026-12-05.json",
		"explanations/RUN-0002_2026-12-06.json",
		"explanations/RUN-0003_2026-12-07.json",
		"explanations/RUN-0004_2026-12-06.json",
		"confirmations/CONF-0001_CASE-2026-12-05_gmv.json",
		"confirmations/CONF-0002_CASE-2026-12-06_gmv.json",
		"confirmations/CONF-0003_CASE-2026-12-06_gmv.json",
		"confirmations/CONF-0004_CASE-2026-12-07_gmv.json",
		"comparisons/CASE-2026-12-05_gmv_before_after.json",
		"comparisons/CASE-2026-12-06_gmv_before_after.json",
		"comparisons/CASE-2026-12-07_gmv_before_after.json",
	}
	for _, rel := range required {
		if _, err := os.Stat(filepath.Join(dataDir, rel)); err != nil {
			t.Errorf("artifact missing: %s: %v", rel, err)
		}
	}
	if _, err := os.Stat(reportPath); err != nil {
		t.Fatalf("report missing: %v", err)
	}

	st := res.Store
	cases := map[string]domain.Case{}
	for _, c := range st.Cases {
		cases[c.CaseID] = c
	}
	assertCase(t, cases["CASE-2026-12-05_gmv"], domain.CaseConfirmed, domain.CauseBusiness, 3, []string{"CONF-0001"})
	c6 := assertCase(t, cases["CASE-2026-12-06_gmv"], domain.CaseConfirmed, domain.CauseLateData, 1, []string{"CONF-0002", "CONF-0003"})
	assertCase(t, cases["CASE-2026-12-07_gmv"], domain.CaseConfirmed, domain.CauseCaliberAdjust, 2, []string{"CONF-0004"})

	if len(c6.Gaps) != 1 || c6.Gaps[0].ConfirmationID != "CONF-0002" {
		t.Fatalf("12-06 gaps = %+v, want one CONF-0002 gap", c6.Gaps)
	}
	historyKinds := []string{}
	for _, h := range c6.History {
		historyKinds = append(historyKinds, h.Kind)
	}
	wantKinds := []string{
		domain.HistoryDetected, domain.HistoryConfirmRejected,
		domain.HistoryExplained, domain.HistoryConfirmAccepted,
	}
	if !equalStrings(historyKinds, wantKinds) {
		t.Fatalf("12-06 history kinds = %v, want %v", historyKinds, wantKinds)
	}

	oldSnap := store.FindSnapshot(st, "SNAP-0004")
	if oldSnap == nil || oldSnap.Agg.Value != 7200 || oldSnap.Agg.RecordCount != 6 {
		t.Fatalf("old snapshot SNAP-0004 mutated/lost: %+v", oldSnap)
	}
	newSnap := store.FindSnapshot(st, "SNAP-0006")
	if newSnap == nil || newSnap.Agg.Value != 12000 || newSnap.Agg.LateRecordCount != 4 {
		t.Fatalf("new snapshot SNAP-0006 wrong: %+v", newSnap)
	}

	var report domain.Report
	reportBytes, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(reportBytes, &report); err != nil {
		t.Fatalf("report JSON invalid: %v", err)
	}
	if len(report.Cases) != 3 || len(report.Cases[1].ExplanationPairs) != 4 {
		t.Fatalf("report bundles wrong: cases=%d", len(report.Cases))
	}
	pair := report.Cases[1].ExplanationPairs[0]
	if pair.Cause != domain.CauseLateData || pair.Before.Status != domain.StatusGap || pair.After.Status != domain.StatusSupported {
		t.Fatalf("late pair not side-by-side before/after: %+v", pair)
	}
}

func assertCase(t *testing.T, c domain.Case, status, cause string, seq int, confs []string) domain.Case {
	t.Helper()
	if c.CaseID == "" {
		t.Fatal("case not found")
	}
	if c.Status != status || c.FixedCause != cause || c.FixedExplanationSeq != seq {
		t.Fatalf("%s = status %s fixed %s#%d, want %s %s#%d", c.CaseID, c.Status, c.FixedCause, c.FixedExplanationSeq, status, cause, seq)
	}
	if !equalStrings(c.ConfirmationIDs, confs) {
		t.Fatalf("%s confirmation ids = %v, want %v", c.CaseID, c.ConfirmationIDs, confs)
	}
	return c
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func loadService(t *testing.T, dataDir string) (*Service, *domain.Store) {
	t.Helper()
	st, err := store.Load(dataDir)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	svc, err := New(dataDir, st)
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	return svc, st
}

func TestRepeatedLateFeedIsIdempotentAndScoped(t *testing.T) {
	dataDir, _, res := runDemoInTemp(t)

	svc, st := loadService(t, dataDir)
	beforeRecords := len(st.Records)
	beforeSnapshots := len(st.Snapshots)

	ir, err := svc.Ingest(mockdata.LateBatch(), fixedNow.Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if ir.Delivery.AcceptedRecords != 0 || ir.Delivery.DuplicateRecords != 4 || ir.Delivery.SentRecords != 4 {
		t.Fatalf("repeat delivery = %+v", ir.Delivery)
	}
	if len(ir.Snapshots) != 0 {
		t.Fatalf("duplicate feed must not recompute snapshots, got %d", len(ir.Snapshots))
	}
	if len(st.Records) != beforeRecords || len(st.Snapshots) != beforeSnapshots {
		t.Fatal("repeat feed mutated records/snapshots")
	}
	if res.Store.Counters.DeliverySeq != 3 {
		t.Fatalf("demo delivery seq = %d, want 3", res.Store.Counters.DeliverySeq)
	}
}

func TestRejectedReconfirmationReturnsCaseToPendingAndPersists(t *testing.T) {
	dataDir, _, _ := runDemoInTemp(t)
	svc, _ := loadService(t, dataDir)

	conf, c, err := svc.Confirm(ConfirmOptions{
		CaseID: "CASE-2026-12-06_gmv", Cause: domain.CauseLateData,
		EvidenceIDs: []string{"EV-MANUAL-1206"}, Reviewer: "cli-check",
		Note: "CLI gate check", At: fixedNow.Add(2 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if conf.Accepted || conf.ConfirmationID != "CONF-0005" || conf.Reconfirms != "CONF-0003" {
		t.Fatalf("unexpected confirmation: %+v", conf)
	}
	if c.Status != domain.CasePending {
		t.Fatalf("status after rejection = %s, want pending_review", c.Status)
	}
	if c.FixedCause != domain.CauseLateData || c.FixedExplanationSeq != 1 {
		t.Fatal("prior fixation must be preserved on rejection")
	}
	if len(c.Gaps) != 2 {
		t.Fatalf("gaps = %d, want 2 (CONF-0002 + CONF-0005)", len(c.Gaps))
	}

	chainPath := filepath.Join(dataDir, "confirmations", "CONF-0005_CASE-2026-12-06_gmv.json")
	raw, err := os.ReadFile(chainPath)
	if err != nil {
		t.Fatalf("confirmation chain file missing: %v", err)
	}
	var saved domain.Confirmation
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Accepted || saved.CaseStatusAfter != domain.CasePending || len(saved.GateChecks) != 1 {
		t.Fatalf("saved chain wrong: %+v", saved)
	}

	reloaded, err := store.Load(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	reloadedCase := store.FindCase(reloaded, "CASE-2026-12-06_gmv")
	if reloadedCase.Status != domain.CasePending || !equalStrings(reloadedCase.ConfirmationIDs, []string{"CONF-0002", "CONF-0003", "CONF-0005"}) {
		t.Fatalf("reloaded case state wrong: status=%s confs=%v", reloadedCase.Status, reloadedCase.ConfirmationIDs)
	}
	if len(reloaded.Confirmations) != 5 {
		t.Fatalf("reloaded confirmations = %d, want 5", len(reloaded.Confirmations))
	}
}

func TestDemoReplayDeterministicStore(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	if _, err := RunDemo(filepath.Join(dir1, "attr"), filepath.Join(dir1, "report.json"), fixedNow); err != nil {
		t.Fatal(err)
	}
	if _, err := RunDemo(filepath.Join(dir2, "attr"), filepath.Join(dir2, "report.json"), fixedNow); err != nil {
		t.Fatal(err)
	}
	b1, err := os.ReadFile(filepath.Join(dir1, "attr", "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(filepath.Join(dir2, "attr", "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b1) != string(b2) {
		t.Fatal("store.json differs between deterministic demo replays")
	}
}
