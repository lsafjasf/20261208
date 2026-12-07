// Package httpapi 暴露导出、审批与审计接口。所有安全判定都发生在
// 服务端，接口层只做参数解析与结果编码。
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"exportguard/internal/id"
	"exportguard/internal/model"
	"exportguard/internal/service"
)

// Server 持有领域服务与时钟。
type Server struct {
	svc *service.Service
	now func() time.Time
}

// NewServer 构造 HTTP 服务。
func NewServer(svc *service.Service, now func() time.Time) *Server {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &Server{svc: svc, now: now}
}

// Handler 注册路由，仅依赖标准库 net/http（Go 1.22+ 的方法与通配符模式）。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/exports", s.handleExport)
	mux.HandleFunc("GET /v1/approvals", s.handleListApprovals)
	mux.HandleFunc("POST /v1/approvals", s.handleCreateApproval)
	mux.HandleFunc("POST /v1/approvals/{id}/revoke", s.handleRevokeApproval)
	mux.HandleFunc("GET /v1/records", s.handleListRecords)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return mux
}

type errorBody struct {
	Error string `json:"error"`
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	var req model.ExportRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: err.Error()})
		return
	}
	resp, err := s.svc.Export(req)
	if err == nil {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	var denied *service.DeniedError
	if errors.As(err, &denied) {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error":            err.Error(),
			"dimension_checks": denied.Reasons,
		})
		return
	}
	writeJSON(w, http.StatusBadRequest, errorBody{Error: err.Error()})
}

type approvalRequest struct {
	TenantID   string   `json:"tenant_id"`
	Role       string   `json:"role"`
	DatasetID  string   `json:"dataset_id"`
	Dimensions []string `json:"dimensions"`
	Reason     string   `json:"reason"`
	ApprovedBy string   `json:"approved_by"`
	ValidFrom  string   `json:"valid_from"`
	ValidUntil string   `json:"valid_until"`
}

func (s *Server) handleCreateApproval(w http.ResponseWriter, r *http.Request) {
	var in approvalRequest
	if err := decode(r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: err.Error()})
		return
	}
	from, err := time.Parse(model.TimeLayout, in.ValidFrom)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: "valid_from must be RFC3339"})
		return
	}
	until, err := time.Parse(model.TimeLayout, in.ValidUntil)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: "valid_until must be RFC3339"})
		return
	}
	if !until.After(from) {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: "valid_until must be after valid_from"})
		return
	}
	if in.TenantID == "" || in.Role == "" || in.DatasetID == "" || len(in.Dimensions) == 0 {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: "tenant_id, role, dataset_id and dimensions are required"})
		return
	}

	approval := model.ExceptionApproval{
		ID:         id.New("apv"),
		TenantID:   in.TenantID,
		Role:       in.Role,
		DatasetID:  in.DatasetID,
		Dimensions: in.Dimensions,
		Reason:     in.Reason,
		ApprovedBy: in.ApprovedBy,
		ValidFrom:  from.UTC().Format(model.TimeLayout),
		ValidUntil: until.UTC().Format(model.TimeLayout),
		CreatedAt:  s.now().UTC().Format(model.TimeLayout),
	}
	created, err := s.svc.Approvals().Create(approval)
	if err != nil {
		writeJSON(w, http.StatusConflict, errorBody{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleListApprovals(w http.ResponseWriter, r *http.Request) {
	includeExpired := r.URL.Query().Get("include_expired") == "true"
	writeJSON(w, http.StatusOK, s.svc.Approvals().List(includeExpired, s.now()))
}

func (s *Server) handleRevokeApproval(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.Approvals().Revoke(r.PathValue("id")); err != nil {
		writeJSON(w, http.StatusNotFound, errorBody{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func (s *Server) handleListRecords(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Records().List())
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
