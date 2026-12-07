package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"exportguard/internal/datasource"
	"exportguard/internal/permission"
	"exportguard/internal/service"
	"exportguard/internal/store"
)

func newTestServer(t *testing.T) (http.Handler, *time.Time) {
	t.Helper()
	fs, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = fs.Close() })

	approvals, _ := store.NewApprovalStore(fs)
	records, _ := store.NewRecordStore(fs)
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	svc := service.New(
		permission.NewPolicy(permission.DefaultGrants()),
		datasource.NewMock(),
		approvals,
		records,
		5,
		func() time.Time { return now },
	)
	return NewServer(svc, func() time.Time { return now }).Handler(), &now
}

func doJSON(t *testing.T, handler http.Handler, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	decoded := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
			// 可能是裸数组（如 /v1/records），回退到 records 键中。
			var list []any
			if err2 := json.Unmarshal(rec.Body.Bytes(), &list); err2 != nil {
				t.Fatalf("decode response %q: %v", rec.Body.String(), err)
			}
			decoded["records"] = list
		}
	}
	return rec, decoded
}

func TestExportDeniedThenSuppressedThenApprovedFlow(t *testing.T) {
	handler, _ := newTestServer(t)

	// 1. 越权维度在服务端被 403 拒绝。
	rec, body := doJSON(t, handler, http.MethodPost, "/v1/exports", map[string]any{
		"tenant_id":  "t-acme",
		"role":       "viewer",
		"dataset_id": "people",
		"dimensions": []string{"region", "job_level"},
		"metric":     "salary_sum",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %v", rec.Code, body)
	}

	exportReq := map[string]any{
		"tenant_id":  "t-acme",
		"role":       "analyst",
		"dataset_id": "people",
		"dimensions": []string{"region", "city"},
		"metric":     "salary_sum",
	}

	// 2. 授权请求中稀少分组默认被抑制。
	rec, body = doJSON(t, handler, http.MethodPost, "/v1/exports", exportReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %v", rec.Code, body)
	}
	suppressed, _ := body["suppressed_count"].(float64)
	if suppressed == 0 {
		t.Fatal("expected suppressed sparse groups before approval")
	}

	// 3. 创建绑定查询维度与有效期的审批。
	rec, approvalBody := doJSON(t, handler, http.MethodPost, "/v1/approvals", map[string]any{
		"tenant_id":   "t-acme",
		"role":        "analyst",
		"dataset_id":  "people",
		"dimensions":  []string{"region", "city"},
		"reason":      "privacy officer approval",
		"approved_by": "privacy@example.com",
		"valid_from":  "2026-01-01T00:00:00Z",
		"valid_until": "2027-01-01T00:00:00Z",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %v", rec.Code, approvalBody)
	}
	if approvalBody["valid_until"] != "2027-01-01T00:00:00Z" {
		t.Fatalf("approval must persist validity window: %v", approvalBody)
	}

	// 4. 审批生效后稀少分组放行，且响应内保留审批依据。
	rec, body = doJSON(t, handler, http.MethodPost, "/v1/exports", exportReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %v", rec.Code, body)
	}
	if body["suppressed_count"].(float64) != 0 {
		t.Fatalf("all groups should be released with valid approval, got %v", body["suppressed_count"])
	}
	decisions := body["group_decisions"].([]any)
	foundBasis := false
	for _, raw := range decisions {
		decision := raw.(map[string]any)
		if basis, ok := decision["approval_basis"].(map[string]any); ok {
			if basis["valid_from"] != "2026-01-01T00:00:00Z" || basis["valid_until"] != "2027-01-01T00:00:00Z" {
				t.Fatalf("approval basis must retain validity window: %v", basis)
			}
			foundBasis = true
		}
	}
	if !foundBasis {
		t.Fatal("expected approval basis in group decisions")
	}

	// 5. 审计记录可查，包含两次导出及审批依据。
	rec, body = doJSON(t, handler, http.MethodGet, "/v1/records", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	records, ok := body["records"].([]any)
	if !ok || len(records) != 2 {
		t.Fatalf("expected two audit records, got %v", body["records"])
	}
	last := records[1].(map[string]any)
	basis, ok := last["approval_basis"].([]any)
	if !ok || len(basis) == 0 {
		t.Fatalf("second export record must retain approval basis: %v", last)
	}
}

func TestApprovalExpiryEnforcedAtRequestTime(t *testing.T) {
	handler, now := newTestServer(t)

	// 当前时间落在审批窗口之外，审批不能放行。
	rec, body := doJSON(t, handler, http.MethodPost, "/v1/approvals", map[string]any{
		"tenant_id":   "t-acme",
		"role":        "analyst",
		"dataset_id":  "people",
		"dimensions":  []string{"region", "city"},
		"reason":      "expired window",
		"valid_from":  "2025-01-01T00:00:00Z",
		"valid_until": "2026-01-01T00:00:00Z",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create expired approval: status %d body %v", rec.Code, body)
	}

	rec, body = doJSON(t, handler, http.MethodPost, "/v1/exports", map[string]any{
		"tenant_id":  "t-acme",
		"role":       "analyst",
		"dataset_id": "people",
		"dimensions": []string{"region", "city"},
		"metric":     "salary_sum",
	})
	if rec.Code != http.StatusOK || body["suppressed_count"].(float64) == 0 {
		t.Fatalf("expired approval must fall back to suppression: status %d body %v", rec.Code, body)
	}

	// 时钟推进到一个未来窗口内的新审批之后，应即时放行。
	*now = time.Date(2028, 6, 1, 0, 0, 0, 0, time.UTC)
	rec, _ = doJSON(t, handler, http.MethodPost, "/v1/approvals", map[string]any{
		"tenant_id":   "t-acme",
		"role":        "analyst",
		"dataset_id":  "people",
		"dimensions":  []string{"region", "city"},
		"reason":      "future window",
		"valid_from":  "2028-01-01T00:00:00Z",
		"valid_until": "2029-01-01T00:00:00Z",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create future approval: %d", rec.Code)
	}
	rec, body = doJSON(t, handler, http.MethodPost, "/v1/exports", map[string]any{
		"tenant_id":  "t-acme",
		"role":       "analyst",
		"dataset_id": "people",
		"dimensions": []string{"region", "city"},
		"metric":     "salary_sum",
	})
	if rec.Code != http.StatusOK || body["suppressed_count"].(float64) != 0 {
		t.Fatalf("future-valid approval should release sparse groups: %v", body)
	}
}

func TestUnknownFieldsRejected(t *testing.T) {
	handler, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodPost, "/v1/exports", bytes.NewReader([]byte(`{
		"tenant_id":"t-acme","role":"analyst","dataset_id":"people",
		"dimensions":["region"],"metric":"salary_sum","is_admin":true
	}`)))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown client-side trust fields must be rejected, got %d", rec.Code)
	}
}
