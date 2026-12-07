package smoke

import (
	"encoding/json"
	"net/http"
	"time"
)

func MockHandler(version string) http.Handler {
	if version == "" {
		version = "v1.0.0"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", readOnly(func(w http.ResponseWriter, _ *http.Request) {
		writeMockJSON(w, http.StatusOK, map[string]any{
			"status":  "ok",
			"version": version,
		})
	}))
	mux.HandleFunc("/api/orders", readOnly(func(w http.ResponseWriter, _ *http.Request) {
		writeMockJSON(w, http.StatusOK, map[string]any{
			"code":    0,
			"orders":  []string{"order-1001", "order-1002"},
			"version": version,
		})
	}))
	mux.HandleFunc("/api/business-error", readOnly(func(w http.ResponseWriter, _ *http.Request) {
		writeMockJSON(w, http.StatusOK, map[string]any{
			"code":    40901,
			"message": "inventory unavailable",
		})
	}))
	mux.HandleFunc("/api/error-500", readOnly(func(w http.ResponseWriter, _ *http.Request) {
		writeMockJSON(w, http.StatusInternalServerError, map[string]any{
			"code":    50001,
			"message": "upstream dependency failed",
		})
	}))
	mux.HandleFunc("/api/slow", readOnly(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
		writeMockJSON(w, http.StatusOK, map[string]any{
			"code":    0,
			"message": "slow but eventually healthy",
		})
	}))
	return mux
}

func readOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "read-only mock", http.StatusMethodNotAllowed)
			return
		}
		next(w, r)
	}
}

func writeMockJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
