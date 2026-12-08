package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"occstore/internal/service"
	"occstore/internal/storage"
)

// Handler exposes the account service over HTTP. Idempotency is mandatory on
// mutating routes and supplied via the Idempotency-Key header, matching the
// common REST convention for retried requests.
type Handler struct {
	svc *service.AccountService
	st  *storage.Store
}

func New(svc *service.AccountService, st *storage.Store) *Handler {
	return &Handler{svc: svc, st: st}
}

const maxBodyBytes = 1 << 20 // 1 MiB

type createRequest struct {
	AccountID string `json:"account_id"`
	Amount    int64  `json:"amount"`
}

type deductRequest struct {
	AccountID       string `json:"account_id"`
	Amount          int64  `json:"amount"`
	ExpectedVersion int64  `json:"expected_version"`
}

type response struct {
	Status         string `json:"status"`
	Version        uint64 `json:"version,omitempty"`
	Amount         int64  `json:"amount,omitempty"`
	CurrentVersion uint64 `json:"current_version,omitempty"`
	CurrentAmount  int64  `json:"current_amount,omitempty"`
	Error          string `json:"error,omitempty"`
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /accounts/{id}", h.getAccount)
	mux.HandleFunc("POST /accounts", h.createAccount)
	mux.HandleFunc("POST /accounts/deduct", h.deduct)
	mux.HandleFunc("GET /metrics", h.metrics)
	return http.MaxBytesHandler(mux, maxBodyBytes)
}

func (h *Handler) getAccount(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	acc, version, ok := h.svc.Read(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, response{Status: "not_found"})
		return
	}
	writeJSON(w, http.StatusOK, response{
		Status:  "ok",
		Version: version,
		Amount:  acc.Amount,
	})
}

func (h *Handler) createAccount(w http.ResponseWriter, r *http.Request) {
	idem := r.Header.Get("Idempotency-Key")
	if idem == "" {
		writeJSON(w, http.StatusBadRequest, response{
			Status: "error",
			Error:  "Idempotency-Key header is required",
		})
		return
	}
	var req createRequest
	if err := decodeBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, response{Status: "error", Error: err.Error()})
		return
	}
	if req.AccountID == "" {
		writeJSON(w, http.StatusBadRequest, response{Status: "error", Error: "account_id is required"})
		return
	}
	oc, err := h.svc.Create(idem, req.AccountID, req.Amount)
	h.writeOutcome(w, oc, err)
}

func (h *Handler) deduct(w http.ResponseWriter, r *http.Request) {
	idem := r.Header.Get("Idempotency-Key")
	if idem == "" {
		writeJSON(w, http.StatusBadRequest, response{
			Status: "error",
			Error:  "Idempotency-Key header is required",
		})
		return
	}
	var req deductRequest
	if err := decodeBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, response{Status: "error", Error: err.Error()})
		return
	}
	if req.AccountID == "" {
		writeJSON(w, http.StatusBadRequest, response{Status: "error", Error: "account_id is required"})
		return
	}
	oc, err := h.svc.Deduct(idem, req.AccountID, req.Amount, req.ExpectedVersion)
	h.writeOutcome(w, oc, err)
}

func (h *Handler) writeOutcome(w http.ResponseWriter, oc storage.Outcome, err error) {
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, storage.ErrBusy):
			status = http.StatusServiceUnavailable
		case errors.Is(err, storage.ErrIdemLimit):
			status = http.StatusTooManyRequests
		case errors.Is(err, storage.ErrKeyTooLong), errors.Is(err, storage.ErrDataTooLarge),
			errors.Is(err, storage.ErrEmptyIdemKey):
			status = http.StatusBadRequest
		}
		writeJSON(w, status, response{Status: "error", Error: err.Error()})
		return
	}
	switch oc.Status {
	case "conflict":
		amount := decodeAmount(oc.Data)
		writeJSON(w, http.StatusConflict, response{
			Status:         "conflict",
			CurrentVersion: oc.Version,
			CurrentAmount:  amount,
			Error:          storage.ErrConflict.Error(),
		})
	case "business_error":
		writeJSON(w, http.StatusUnprocessableEntity, response{
			Status: "business_error",
			Error:  oc.BizError,
		})
	default:
		writeJSON(w, http.StatusOK, response{
			Status:  "ok",
			Version: oc.Version,
			Amount:  decodeAmount(oc.Data),
		})
	}
}

func (h *Handler) metrics(w http.ResponseWriter, r *http.Request) {
	s := h.st.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"commits":         s.Commits,
		"replays":         s.Replays,
		"conflicts":       s.Conflicts,
		"business_errors": s.BusinessErrors,
		"rejected_busy":   s.RejectedBusy,
		"dedup_entries":   s.DedupEntries,
		"records":         s.Records,
		"wal_bytes":       s.WALBytes,
		"queue_depth":     s.QueueDepth,
		"p99_commit_ms":   float64(s.P99Commit.Microseconds()) / 1000.0,
		"avg_commit_ms":   float64(s.AvgCommit.Microseconds()) / 1000.0,
	})
}

func decodeBody(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func decodeAmount(data []byte) int64 {
	var acc struct {
		Amount int64 `json:"amount"`
	}
	if err := json.Unmarshal(data, &acc); err != nil {
		return 0
	}
	return acc.Amount
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
