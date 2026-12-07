package mock

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"time"

	"litcompare/internal/domain"
)

// Client 调用本地 mock 比对服务。
type Client struct {
	baseURL    string
	httpClient *http.Client
	maxRetries int
	backoff    time.Duration
}

// NewClient 构造 mock 客户端。
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		maxRetries: 3,
		backoff:    100 * time.Millisecond,
	}
}

// ComparePaper 抽取单篇论文的样例并交给 mock 比对，返回按 evidence_id 索引的结果。
func (c *Client) ComparePaper(ctx context.Context, paper domain.Paper) (map[string]CompareResult, error) {
	req := CompareRequest{
		RequestID: fmt.Sprintf("req-%s-%d", paper.PaperID, rand.Int64()),
		PaperID:   paper.PaperID,
	}
	for _, ev := range paper.Evidence {
		req.Items = append(req.Items, CompareItem{
			EvidenceID: ev.EvidenceID,
			ObjectRaw:  ev.ObjectRaw,
			MethodRaw:  ev.MethodRaw,
		})
	}

	var resp CompareResponse
	if err := c.postWithRetry(ctx, "/compare", req, &resp); err != nil {
		return nil, fmt.Errorf("论文 %s 比对失败: %w", paper.PaperID, err)
	}
	indexed := make(map[string]CompareResult, len(resp.Results))
	for _, result := range resp.Results {
		indexed[result.EvidenceID] = result
	}
	return indexed, nil
}

func (c *Client) postWithRetry(ctx context.Context, path string, body, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("编码请求: %w", err)
	}
	var lastErr error
	for attempt := range c.maxRetries {
		if err := ctx.Err(); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			c.baseURL+path, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		resp, err := c.httpClient.Do(req)
		if err == nil {
			decodeErr := json.NewDecoder(resp.Body).Decode(out)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK && decodeErr == nil {
				return nil
			}
			if decodeErr != nil {
				lastErr = fmt.Errorf("状态 %d 且响应解码失败: %w", resp.StatusCode, decodeErr)
			} else {
				lastErr = fmt.Errorf("mock 返回状态 %d", resp.StatusCode)
			}
		} else {
			lastErr = err
		}
		if attempt < c.maxRetries-1 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.backoff*time.Duration(1<<attempt) +
				time.Duration(rand.Int64N(int64(c.backoff/2)))):
			}
		}
	}
	return fmt.Errorf("重试 %d 次后仍失败: %w", c.maxRetries, lastErr)
}
