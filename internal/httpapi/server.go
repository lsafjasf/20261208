package httpapi

import (
	"encoding/json"
	"net/http"

	"nlqlineage/internal/model"
	"nlqlineage/internal/pipeline"
)

// Server 暴露请求接入、人工选择、血缘查询与回退接口。
type Server struct {
	svc *pipeline.Service
	mux *http.ServeMux
}

func NewServer(svc *pipeline.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mux.HandleFunc("POST /v1/requests", s.ingest)
	s.mux.HandleFunc("POST /v1/decisions", s.decide)
	s.mux.HandleFunc("GET /v1/lineages", s.listLineages)
	s.mux.HandleFunc("GET /v1/lineages/{id}", s.getLineage)
	s.mux.HandleFunc("POST /v1/lineages/{id}/rollback", s.rollback)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) ingest(w http.ResponseWriter, r *http.Request) {
	var req model.Request
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, err := s.svc.Ingest(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) decide(w http.ResponseWriter, r *http.Request) {
	var in pipeline.DecisionInput
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, err := s.svc.Decide(in)
	if err != nil {
		var blocked *pipeline.ErrBlocked
		if asBlocked(err, &blocked) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error":   err.Error(),
				"blocked": result.Blocked,
			})
			return
		}
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) listLineages(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"lineage_ids": s.svc.Lineages()})
}

func (s *Server) getLineage(w http.ResponseWriter, r *http.Request) {
	ls, err := s.svc.Lineage(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, ls)
}

func (s *Server) rollback(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TargetVersion int    `json:"target_version"`
		Reason        string `json:"reason"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	record, err := s.svc.Rollback(r.PathValue("id"), body.TargetVersion, body.Reason)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func decode(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
