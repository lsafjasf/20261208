package store

import (
	"path/filepath"
	"testing"
	"time"

	"exportguard/internal/model"
)

func TestApprovalLifecycleAndValidityWindow(t *testing.T) {
	fs, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = fs.Close() })

	approvals, err := NewApprovalStore(fs)
	if err != nil {
		t.Fatalf("new approval store: %v", err)
	}

	approval := model.ExceptionApproval{
		ID:         "apv-1",
		TenantID:   "t-acme",
		Role:       "analyst",
		DatasetID:  "people",
		Dimensions: []string{"region", "city"},
		Reason:     "privacy review",
		ValidFrom:  "2026-01-01T00:00:00Z",
		ValidUntil: "2026-02-01T00:00:00Z",
	}
	if _, err := approvals.Create(approval); err != nil {
		t.Fatalf("create approval: %v", err)
	}

	// 重新从磁盘加载，验证 JSON 持久化往返。
	reloaded, err := NewApprovalStore(fs)
	if err != nil {
		t.Fatalf("reload approvals: %v", err)
	}

	inside := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	if got, ok := reloaded.FindValid("t-acme", "analyst", "people", []string{"city", "region"}, inside); !ok || got.ID != "apv-1" {
		t.Fatalf("expected approval inside validity window, got ok=%v id=%q", ok, got.ID)
	}

	expired := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	if _, ok := reloaded.FindValid("t-acme", "analyst", "people", []string{"region", "city"}, expired); ok {
		t.Fatal("expired approval must not match")
	}

	before := time.Date(2025, 12, 31, 23, 59, 0, 0, time.UTC)
	if _, ok := reloaded.FindValid("t-acme", "analyst", "people", []string{"region", "city"}, before); ok {
		t.Fatal("not-yet-valid approval must not match")
	}

	// 维度集合必须精确匹配，宽泛审批不能用于其他查询。
	if _, ok := reloaded.FindValid("t-acme", "analyst", "people", []string{"region"}, inside); ok {
		t.Fatal("approval must not match a different dimension set")
	}

	// 租户隔离。
	if _, ok := reloaded.FindValid("t-globex", "analyst", "people", []string{"region", "city"}, inside); ok {
		t.Fatal("approval must not match another tenant")
	}

	if len(reloaded.List(false, expired)) != 0 {
		t.Fatal("expired approvals should be hidden by default")
	}
	if len(reloaded.List(true, expired)) != 1 {
		t.Fatal("include_expired should still return the approval")
	}
}

func TestRevokedApprovalNeverMatches(t *testing.T) {
	fs, _ := Open(filepath.Join(t.TempDir(), "data"))
	t.Cleanup(func() { _ = fs.Close() })
	approvals, _ := NewApprovalStore(fs)

	approval := model.ExceptionApproval{
		ID:         "apv-2",
		TenantID:   "t-acme",
		Role:       "analyst",
		DatasetID:  "people",
		Dimensions: []string{"region"},
		ValidFrom:  "2026-01-01T00:00:00Z",
		ValidUntil: "2027-01-01T00:00:00Z",
	}
	if _, err := approvals.Create(approval); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := approvals.Revoke("apv-2"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	if _, ok := approvals.FindValid("t-acme", "analyst", "people", []string{"region"}, now); ok {
		t.Fatal("revoked approval must never match")
	}
}

func TestRecordStoreRoundTrip(t *testing.T) {
	fs, _ := Open(filepath.Join(t.TempDir(), "data"))
	t.Cleanup(func() { _ = fs.Close() })
	records, _ := NewRecordStore(fs)

	record := model.ExportRecord{
		RequestID:       "req-1",
		TenantID:        "t-acme",
		Dimensions:      []string{"region"},
		MinSampleSize:   5,
		SuppressedCount: 1,
		ApprovalBasis: []model.ApprovalBasis{{
			ApprovalID: "apv-1",
			ValidFrom:  "2026-01-01T00:00:00Z",
			ValidUntil: "2026-02-01T00:00:00Z",
		}},
	}
	if err := records.Append(record); err != nil {
		t.Fatalf("append: %v", err)
	}
	reloaded, err := NewRecordStore(fs)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	got := reloaded.List()
	if len(got) != 1 || got[0].RequestID != "req-1" {
		t.Fatalf("unexpected records: %+v", got)
	}
	if got[0].ApprovalBasis[0].ValidUntil != "2026-02-01T00:00:00Z" {
		t.Fatal("approval basis validity window must survive JSON round trip")
	}
}
