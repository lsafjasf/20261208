// Package mock 提供本地 HTTP mock 比对服务。
// 真实环境中维度归一化由外部比对服务完成，这里用本地 mock 复刻其协议，
// 客户端只依赖请求/响应结构，不直接访问同义词典。
package mock

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"litcompare/internal/synonym"
)

// CompareItem 是单条待比对证据的原始维度。
type CompareItem struct {
	EvidenceID string `json:"evidence_id"`
	ObjectRaw  string `json:"object_raw"`
	MethodRaw  string `json:"method_raw"`
}

// CompareRequest 是一次样例比对请求。
type CompareRequest struct {
	RequestID string        `json:"request_id"`
	PaperID   string        `json:"paper_id"`
	Items     []CompareItem `json:"items"`
}

// CompareResult 是单条证据的同义维度归一化结果。
type CompareResult struct {
	EvidenceID      string `json:"evidence_id"`
	ObjectRaw       string `json:"object_raw"`
	MethodRaw       string `json:"method_raw"`
	ObjectCanonical string `json:"object_canonical"`
	MethodCanonical string `json:"method_canonical"`
}

// CompareResponse 是 mock 的比对响应。
type CompareResponse struct {
	RequestID string          `json:"request_id"`
	PaperID   string          `json:"paper_id"`
	Results   []CompareResult `json:"results"`
}

// Server 是本地 mock 比对服务。
type Server struct {
	baseURL string
	http    *http.Server
	ln      net.Listener
}

// NewHandler 构造 mock 的 HTTP handler，可用于 httptest。
func NewHandler(dict *synonym.Dictionary) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /compare", func(w http.ResponseWriter, r *http.Request) {
		var req CompareRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		resp := CompareResponse{RequestID: req.RequestID, PaperID: req.PaperID}
		for _, item := range req.Items {
			resp.Results = append(resp.Results, CompareResult{
				EvidenceID:      item.EvidenceID,
				ObjectRaw:       item.ObjectRaw,
				MethodRaw:       item.MethodRaw,
				ObjectCanonical: dict.NormalizeObject(item.ObjectRaw),
				MethodCanonical: dict.NormalizeMethod(item.MethodRaw),
			})
		}
		slog.Info("mock 比对完成", "request_id", req.RequestID,
			"paper_id", req.PaperID, "items", len(req.Items))
		writeJSON(w, http.StatusOK, resp)
	})
	return mux
}

// Start 在随机空闲端口启动 mock 服务，返回的 Server 已就绪。
func Start(dict *synonym.Dictionary) (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("启动 mock 监听: %w", err)
	}
	return serve(dict, ln)
}

// StartAt 在指定地址启动 mock 服务。
func StartAt(dict *synonym.Dictionary, addr string) (*Server, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("启动 mock 监听 %s: %w", addr, err)
	}
	return serve(dict, ln)
}

func serve(dict *synonym.Dictionary, ln net.Listener) (*Server, error) {
	srv := &http.Server{Handler: NewHandler(dict)}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			slog.Error("mock 服务异常", "err", err)
		}
	}()
	return &Server{baseURL: "http://" + ln.Addr().String(), http: srv, ln: ln}, nil
}

// BaseURL 返回 mock 服务地址。
func (s *Server) BaseURL() string { return s.baseURL }

// Close 优雅关闭 mock 服务。
func (s *Server) Close() error {
	return s.http.Shutdown(context.Background())
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("写响应失败", "err", err)
	}
}
