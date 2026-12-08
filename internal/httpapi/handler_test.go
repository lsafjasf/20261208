package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"occstore/internal/service"
	"occstore/internal/storage"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	cfg := storage.DefaultConfig(filepath.Join(t.TempDir(), "data"))
	cfg.GroupMaxWait = 0
	st, err := storage.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := service.NewAccountService(st)
	return New(svc, st).Routes()
}

func doJSON(t *testing.T, h http.Handler, method, target, idem string, body any) (int, response) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, target, &buf)
	if idem != "" {
		req.Header.Set("Idempotency-Key", idem)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var resp response
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return rec.Code, resp
}

// Full HTTP path: create, duplicate retries with one key deduct once, and a
// stale expected_version produces a 409 conflict rather than an overwrite.
func TestDeductIdempotencyAndConflictOverHTTP(t *testing.T) {
	h := newTestServer(t)

	code, resp := doJSON(t, h, http.MethodPost, "/accounts", "create-1",
		createRequest{AccountID: "acct", Amount: 100})
	if code != http.StatusOK || resp.Status != "ok" || resp.Amount != 100 || resp.Version != 1 {
		t.Fatalf("create: code=%d resp=%+v", code, resp)
	}

	// Three disconnected retries carrying the same key: only one deduction.
	for i := 0; i < 3; i++ {
		code, resp = doJSON(t, h, http.MethodPost, "/accounts/deduct", "dedup-1",
			deductRequest{AccountID: "acct", Amount: 30, ExpectedVersion: 1})
		if code != http.StatusOK || resp.Status != "ok" || resp.Amount != 70 {
			t.Fatalf("deduct retry %d: code=%d resp=%+v", i, code, resp)
		}
	}

	code, get := doJSON(t, h, http.MethodGet, "/accounts/acct", "", nil)
	if code != http.StatusOK || get.Amount != 70 || get.Version != 2 {
		t.Fatalf("balance after retries: code=%d resp=%+v", code, get)
	}

	// Stale version 1 against current version 2 must be an identifiable 409.
	code, conflict := doJSON(t, h, http.MethodPost, "/accounts/deduct", "dedup-stale",
		deductRequest{AccountID: "acct", Amount: 10, ExpectedVersion: 1})
	if code != http.StatusConflict || conflict.Status != "conflict" ||
		conflict.CurrentVersion != 2 || conflict.CurrentAmount != 70 {
		t.Fatalf("conflict: code=%d resp=%+v", code, conflict)
	}

	// A fresh read-then-commit (version 2) succeeds and is itself idempotent.
	code, ok := doJSON(t, h, http.MethodPost, "/accounts/deduct", "dedup-2",
		deductRequest{AccountID: "acct", Amount: 20, ExpectedVersion: 2})
	if code != http.StatusOK || ok.Amount != 50 || ok.Version != 3 {
		t.Fatalf("fresh deduct: code=%d resp=%+v", code, ok)
	}
}

func TestMissingIdempotencyKeyRejected(t *testing.T) {
	h := newTestServer(t)
	code, resp := doJSON(t, h, http.MethodPost, "/accounts/deduct", "",
		deductRequest{AccountID: "acct", Amount: 1, ExpectedVersion: 1})
	if code != http.StatusBadRequest || resp.Error == "" {
		t.Fatalf("expected 400 with error, code=%d resp=%+v", code, resp)
	}
}
