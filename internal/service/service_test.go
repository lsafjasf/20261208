package service

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"exportguard/internal/datasource"
	"exportguard/internal/model"
	"exportguard/internal/permission"
	"exportguard/internal/store"
)

type fixture struct {
	svc       *Service
	approvals *store.ApprovalStore
	records   *store.RecordStore
	clock     *time.Time
}

func newFixture(t *testing.T, minSampleSize int) fixture {
	t.Helper()
	fs, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = fs.Close() })

	approvals, err := store.NewApprovalStore(fs)
	if err != nil {
		t.Fatalf("approvals: %v", err)
	}
	records, err := store.NewRecordStore(fs)
	if err != nil {
		t.Fatalf("records: %v", err)
	}
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	clock := now
	svc := New(
		permission.NewPolicy(permission.DefaultGrants()),
		datasource.NewMock(),
		approvals,
		records,
		minSampleSize,
		func() time.Time { return clock },
	)
	return fixture{svc: svc, approvals: approvals, records: records, clock: &clock}
}

func TestDimensionByDimensionAuthorization(t *testing.T) {
	fx := newFixture(t, 5)

	// viewer 没有 job_level 维度权限：逐项检查必须在服务端拒绝。
	_, err := fx.svc.Export(model.ExportRequest{
		TenantID:   "t-acme",
		Role:       "viewer",
		DatasetID:  "people",
		Dimensions: []string{"region", "job_level"},
		Metric:     "salary_sum",
	})
	var denied *DeniedError
	if !errors.As(err, &denied) {
		t.Fatalf("expected DeniedError, got %v", err)
	}
	if len(denied.Reasons) != 1 || denied.Reasons[0].Dimension != "job_level" {
		t.Fatalf("unexpected denied reasons: %+v", denied.Reasons)
	}

	// 同租户的 analyst 拥有该维度，请求可以进入样本量阶段。
	resp, err := fx.svc.Export(model.ExportRequest{
		TenantID:   "t-acme",
		Role:       "analyst",
		DatasetID:  "people",
		Dimensions: []string{"region", "job_level"},
		Metric:     "salary_sum",
	})
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	for _, check := range resp.DimensionChecks {
		if check.Decision != model.DecisionAllowed {
			t.Fatalf("dimension %s should be allowed: %s", check.Dimension, check.Reason)
		}
	}
}

func TestSparseGroupsSuppressedWithoutApproval(t *testing.T) {
	fx := newFixture(t, 5)

	resp, err := fx.svc.Export(model.ExportRequest{
		TenantID:   "t-acme",
		Role:       "analyst",
		DatasetID:  "people",
		Dimensions: []string{"region", "city"},
		Metric:     "salary_sum",
	})
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if resp.SuppressedCount == 0 {
		t.Fatal("expected sparse single-person groups to be suppressed")
	}
	for _, decision := range resp.GroupDecisions {
		if decision.Count < 5 && decision.Decision != model.DecisionSuppressed {
			t.Fatalf("group %s with count %d must be suppressed", decision.Key, decision.Count)
		}
	}
	for _, group := range resp.Groups {
		decision := findDecision(resp.GroupDecisions, group.Key)
		if decision.Decision == model.DecisionSuppressed && group.Value != nil {
			t.Fatalf("suppressed group %s must not leak its metric value", group.Key)
		}
	}
}

func TestValidApprovalReleasesSparseGroupAndRecordsBasis(t *testing.T) {
	fx := newFixture(t, 5)
	approval := model.ExceptionApproval{
		ID:         "apv-west-city",
		TenantID:   "t-acme",
		Role:       "analyst",
		DatasetID:  "people",
		Dimensions: []string{"region", "city"},
		Reason:     "approved field review",
		ValidFrom:  "2026-01-01T00:00:00Z",
		ValidUntil: "2027-01-01T00:00:00Z",
		CreatedAt:  "2026-01-01T00:00:00Z",
	}
	if _, err := fx.approvals.Create(approval); err != nil {
		t.Fatalf("create approval: %v", err)
	}

	resp, err := fx.svc.Export(model.ExportRequest{
		TenantID:   "t-acme",
		Role:       "analyst",
		DatasetID:  "people",
		Dimensions: []string{"region", "city"},
		Metric:     "salary_sum",
	})
	if err != nil {
		t.Fatalf("export: %v", err)
	}

	released := 0
	for _, decision := range resp.GroupDecisions {
		if decision.Count < 5 {
			if decision.Decision != model.DecisionAllowed || decision.ApprovalID != "apv-west-city" {
				t.Fatalf("sparse group %s should be released by approval, got %+v", decision.Key, decision)
			}
			if decision.ApprovalBasis == nil || decision.ApprovalBasis.ValidUntil != approval.ValidUntil {
				t.Fatalf("approval basis with validity window must be retained: %+v", decision.ApprovalBasis)
			}
			released++
		}
	}
	if released == 0 {
		t.Fatal("expected at least one sparse group released via approval")
	}

	records := fx.records.List()
	if len(records) != 1 || len(records[0].ApprovalBasis) == 0 {
		t.Fatalf("export record must retain approval basis: %+v", records)
	}
}

func TestExpiredApprovalFallsBackToSampleSizeCheck(t *testing.T) {
	fx := newFixture(t, 5)
	expired := model.ExceptionApproval{
		ID:         "apv-old",
		TenantID:   "t-acme",
		Role:       "analyst",
		DatasetID:  "people",
		Dimensions: []string{"region", "city"},
		ValidFrom:  "2025-01-01T00:00:00Z",
		ValidUntil: "2026-01-01T00:00:00Z",
	}
	if _, err := fx.approvals.Create(expired); err != nil {
		t.Fatalf("create approval: %v", err)
	}

	resp, err := fx.svc.Export(model.ExportRequest{
		TenantID:   "t-acme",
		Role:       "analyst",
		DatasetID:  "people",
		Dimensions: []string{"region", "city"},
		Metric:     "salary_sum",
	})
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	for _, decision := range resp.GroupDecisions {
		if decision.Count < 5 {
			if decision.Decision != model.DecisionSuppressed || decision.ApprovalID != "" {
				t.Fatalf("expired approval must not release group %s: %+v", decision.Key, decision)
			}
		}
	}
	if len(resp.Groups) == 0 {
		t.Fatal("expected groups to still be returned, with sparse ones suppressed")
	}
}

func TestHistoryCannotBypassFreshEvaluation(t *testing.T) {
	fx := newFixture(t, 5)
	req := model.ExportRequest{
		TenantID:   "t-acme",
		Role:       "analyst",
		DatasetID:  "people",
		Dimensions: []string{"region", "city"},
		Metric:     "salary_sum",
	}

	// 第一次导出：审批有效，稀少切片被放行并留下审计记录。
	valid := model.ExceptionApproval{
		ID:         "apv-window",
		TenantID:   "t-acme",
		Role:       "analyst",
		DatasetID:  "people",
		Dimensions: []string{"region", "city"},
		ValidFrom:  "2026-01-01T00:00:00Z",
		ValidUntil: "2027-01-01T00:00:00Z",
	}
	if _, err := fx.approvals.Create(valid); err != nil {
		t.Fatalf("create approval: %v", err)
	}
	first, err := fx.svc.Export(req)
	if err != nil {
		t.Fatalf("first export: %v", err)
	}
	if first.SuppressedCount != 0 {
		t.Fatalf("all groups should be released while approval is valid, suppressed=%d", first.SuppressedCount)
	}

	// 吊销审批后再次导出：历史记录不能作为放行依据，必须重新抑制。
	if err := fx.approvals.Revoke("apv-window"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	second, err := fx.svc.Export(req)
	if err != nil {
		t.Fatalf("second export: %v", err)
	}
	if second.SuppressedCount == 0 {
		t.Fatal("sparse groups must be suppressed again after approval revocation")
	}
	if len(fx.records.List()) != 2 {
		t.Fatal("both exports must leave audit records, but records never authorize exports")
	}
}

func TestTenantIsolation(t *testing.T) {
	fx := newFixture(t, 5)
	_, err := fx.svc.Export(model.ExportRequest{
		TenantID:   "t-globex",
		Role:       "viewer",
		DatasetID:  "people",
		Dimensions: []string{"region"},
		Metric:     "salary_sum",
	})
	var denied *DeniedError
	if !errors.As(err, &denied) {
		t.Fatalf("globex viewer must be denied by server policy, got %v", err)
	}
}

func findDecision(decisions []model.GroupDecision, key string) model.GroupDecision {
	for _, decision := range decisions {
		if decision.Key == key {
			return decision
		}
	}
	return model.GroupDecision{}
}
