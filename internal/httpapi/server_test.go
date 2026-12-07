package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"nlqlineage/internal/model"
	"nlqlineage/internal/pipeline"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	svc, err := pipeline.OpenService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	req := model.Request{
		ID:   "req-http",
		Text: "按地区统计",
		Rows: []model.Row{
			{"region": "华东", "gross_amount": 120.0, "net_amount": 100.0},
		},
		Candidates: []model.Candidate{
			{
				ID:               "q-mixed",
				Viz:              model.VizConfig{Dimension: "region", Measure: "gross_amount"},
				TableExplanation: model.Explanation{Operation: "sum", Field: "net_amount"},
				ChartExplanation: model.Explanation{Operation: "sum", Field: "gross_amount"},
			},
			{
				ID:               "q-net",
				Viz:              model.VizConfig{Dimension: "region", Measure: "net_amount"},
				TableExplanation: model.Explanation{Operation: "sum", Field: "net_amount"},
				ChartExplanation: model.Explanation{Operation: "sum", Field: "net_amount"},
			},
		},
	}
	ingest, err := svc.Ingest(req)
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(svc), ingest.LineageID
}

func postJSON(t *testing.T, h http.Handler, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec, out
}

func TestDecideConflictReturns409(t *testing.T) {
	server, lineageID := newTestServer(t)
	rec, body := postJSON(t, server.Handler(), "/v1/decisions", map[string]any{
		"lineage_id":          lineageID,
		"chosen_candidate_id": "q-mixed",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("冲突应返回 409，实际 %d", rec.Code)
	}
	if body["blocked"] == nil {
		t.Fatal("409 响应应携带 blocked 明细")
	}
}

func TestPublishAndRollbackFlow(t *testing.T) {
	server, lineageID := newTestServer(t)
	rec, body := postJSON(t, server.Handler(), "/v1/decisions", map[string]any{
		"lineage_id":          lineageID,
		"chosen_candidate_id": "q-net",
		"chosen_reason":       "口径一致",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("发布应返回 201，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	bundle, ok := body["bundle"].(map[string]any)
	if !ok {
		t.Fatal("响应应包含 bundle")
	}
	coord := bundle["coord"].(map[string]any)
	version := int(coord["version"].(float64))

	rec2, body2 := postJSON(t, server.Handler(),
		"/v1/lineages/"+lineageID+"/rollback",
		map[string]any{"target_version": 0, "reason": "全部撤回"})
	if rec2.Code != http.StatusOK {
		t.Fatalf("回退应返回 200，实际 %d", rec2.Code)
	}
	withdrawn := body2["withdrawn_versions"].([]any)
	if len(withdrawn) != 1 || int(withdrawn[0].(float64)) != version {
		t.Fatalf("应撤回版本 v%d，实际 %v", version, withdrawn)
	}
}

func TestHealth(t *testing.T) {
	server, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("健康检查应返回 200，实际 %d", rec.Code)
	}
}
