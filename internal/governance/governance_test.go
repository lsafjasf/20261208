package governance

import (
	"path/filepath"
	"testing"
	"time"

	"synthgov/internal/datagen"
	"synthgov/internal/privacy"
)

func testFixture(t *testing.T) ([]datagen.Record, []datagen.Batch, map[string]privacy.Report, time.Time) {
	t.Helper()
	real := datagen.RealSamples()
	risky := datagen.RiskyBatch(real)
	clean := datagen.CleanBatch(real)
	batches := []datagen.Batch{risky, clean}
	th := privacy.DefaultThresholds()
	reports := map[string]privacy.Report{
		risky.ID: privacy.CheckBatch(real, risky, th),
		clean.ID: privacy.CheckBatch(real, clean, th),
	}
	return real, batches, reports, time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
}

func TestAdmissionApprovalBinding(t *testing.T) {
	_, batches, reports, now := testFixture(t)
	clean := batches[1]
	reg := &Registry{}
	ledger := &Ledger{}

	// 无批准 -> 拒绝。
	d := Evaluate(AdmissionRequest{clean.ID, clean.Purpose, clean.Recipient}, reg, ledger, reports, now)
	if d.Allowed {
		t.Fatal("无批准不应准入")
	}

	// 批准后用途与接收方一致 -> 放行。
	if err := reg.Grant(Approval{
		BatchID: clean.ID, Purpose: clean.Purpose, Recipient: clean.Recipient,
		ApprovedAt: now, ExpiresAt: now.Add(30 * 24 * time.Hour), Approver: "dpo",
	}); err != nil {
		t.Fatal(err)
	}
	d = Evaluate(AdmissionRequest{clean.ID, clean.Purpose, clean.Recipient}, reg, ledger, reports, now)
	if !d.Allowed {
		t.Fatalf("一致批准应放行: %v", d.Reasons)
	}

	// 接收方变化 -> 拒绝并要求重新审批。
	d = Evaluate(AdmissionRequest{clean.ID, clean.Purpose, "team-ads"}, reg, ledger, reports, now)
	if d.Allowed {
		t.Fatal("接收方变化不应放行")
	}

	// 用途变化 -> 同样拒绝。
	d = Evaluate(AdmissionRequest{clean.ID, "external-sharing", clean.Recipient}, reg, ledger, reports, now)
	if d.Allowed {
		t.Fatal("用途变化不应放行")
	}
}

func TestRiskyBatchBlockedByPrivacy(t *testing.T) {
	_, batches, reports, now := testFixture(t)
	risky := batches[0]
	reg := &Registry{}
	if err := reg.Grant(Approval{
		BatchID: risky.ID, Purpose: risky.Purpose, Recipient: risky.Recipient,
		ApprovedAt: now, ExpiresAt: now.Add(time.Hour), Approver: "dpo",
	}); err != nil {
		t.Fatal(err)
	}
	d := Evaluate(AdmissionRequest{risky.ID, risky.Purpose, risky.Recipient}, reg, &Ledger{}, reports, now)
	if d.Allowed {
		t.Fatal("隐私检查未通过的批次即使有批准也不得准入")
	}
}

func TestPurgeTracesDerivedContent(t *testing.T) {
	real, batches, reports, now := testFixture(t)
	clean := batches[1]
	reg := &Registry{}
	ledger := &Ledger{}
	_ = reg.Grant(Approval{
		BatchID: clean.ID, Purpose: clean.Purpose, Recipient: clean.Recipient,
		ApprovedAt: now, ExpiresAt: now.Add(time.Hour), Approver: "dpo",
	})

	target := real[0].ID
	entry := ledger.PurgeSample(target, batches, now)
	if len(entry.DerivedRecordIDs) == 0 {
		t.Fatal("应追溯到派生合成记录")
	}
	if !contains(entry.BatchIDs, clean.ID) {
		t.Fatal("派生记录所属批次应被隔离")
	}

	d := Evaluate(AdmissionRequest{clean.ID, clean.Purpose, clean.Recipient}, reg, ledger, reports, now)
	if d.Allowed {
		t.Fatal("被隔离批次即使批准一致也不得准入")
	}
}

func TestRegistryAndLedgerPersistence(t *testing.T) {
	dir := t.TempDir()
	regPath := filepath.Join(dir, "approvals.json")
	ledgerPath := filepath.Join(dir, "quarantine.json")
	now := time.Now().UTC()

	reg, err := LoadRegistry(regPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Grant(Approval{
		BatchID: "b1", Purpose: "model-training", Recipient: "team-research",
		ApprovedAt: now, ExpiresAt: now.Add(time.Hour), Approver: "dpo",
	}); err != nil {
		t.Fatal(err)
	}
	reg2, err := LoadRegistry(regPath)
	if err != nil || len(reg2.Approvals) != 1 {
		t.Fatalf("批准注册表持久化失败: %v %v", err, reg2)
	}

	ledger, err := LoadLedger(ledgerPath)
	if err != nil {
		t.Fatal(err)
	}
	real := datagen.RealSamples()
	batches := []datagen.Batch{datagen.CleanBatch(real)}
	ledger.PurgeSample(real[0].ID, batches, now)
	if err := ledger.Save(); err != nil {
		t.Fatal(err)
	}
	ledger2, err := LoadLedger(ledgerPath)
	if err != nil || len(ledger2.Entries) != 1 {
		t.Fatalf("隔离清单持久化失败: %v %v", err, ledger2)
	}
}

func contains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}
