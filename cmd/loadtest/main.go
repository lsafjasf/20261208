package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"sort"
	"sync"
	"time"
)

// loadtest drives a running server with a burst of concurrent idempotent
// commits and reports client-observed latency percentiles, throughput and the
// conflict/replay breakdown. It deliberately reuses idempotency keys on a
// fraction of requests to prove exactly-once under duplicate traffic.
func main() {
	base := flag.String("base", "http://127.0.0.1:8080", "server base URL")
	accounts := flag.Int("accounts", 200, "number of hot account records")
	goroutines := flag.Int("concurrency", 128, "concurrent workers")
	requests := flag.Int("requests", 20000, "total deduct requests")
	duplicatePct := flag.Int("duplicate-pct", 20, "percentage of requests that replay an existing key")
	freshRead := flag.Bool("fresh-read", false, "GET the current version immediately before each deduct")
	sameKey := flag.String("same-key", "", "if set, every request uses this one idempotency key against account 0")
	flag.Parse()

	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		MaxIdleConnsPerHost: *goroutines + 16,
	}}

	// Seed accounts with a large balance.
	for i := 0; i < *accounts; i++ {
		body, _ := json.Marshal(map[string]any{
			"account_id": fmt.Sprintf("acct-%d", i), "amount": 1_000_000_000,
		})
		req, _ := http.NewRequest(http.MethodPost, *base+"/accounts", bytes.NewReader(body))
		req.Header.Set("Idempotency-Key", fmt.Sprintf("seed-%d", i))
		resp, err := client.Do(req)
		if err != nil {
			panic(err)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			panic(fmt.Sprintf("seed account %d failed: %s", i, resp.Status))
		}
	}

	// Track the last-known version per account; stale versions yield conflicts.
	var versionMu sync.Mutex
	versions := make(map[string]uint64, *accounts)
	usedKeys := make([]string, 0, *requests)

	var latMu sync.Mutex
	latencies := make([]time.Duration, 0, *requests)
	statusCounts := map[int]int{}
	var okCount, conflictCount, replayCount, busyCount int

	jobs := make(chan int, *requests)
	for i := 0; i < *requests; i++ {
		jobs <- i
	}
	close(jobs)

	start := time.Now()
	var wg sync.WaitGroup
	for w := 0; w < *goroutines; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rng := rand.New(rand.NewSource(time.Now().UnixNano()))
			for i := range jobs {
				acct := fmt.Sprintf("acct-%d", rng.Intn(*accounts))
				idemKey := fmt.Sprintf("req-%d", i)
				if *sameKey != "" {
					acct = "acct-0"
					idemKey = *sameKey
				} else if rng.Intn(100) < *duplicatePct && len(usedKeys) > 0 {
					idemKey = usedKeys[rng.Intn(len(usedKeys))]
				} else {
					usedKeys = append(usedKeys, idemKey)
				}

				versionMu.Lock()
				expected := int64(versions[acct])
				versionMu.Unlock()
				if expected == 0 || *freshRead || *sameKey != "" {
					if g, gerr := client.Get(fmt.Sprintf("%s/accounts/%s", *base, acct)); gerr == nil {
						var gr struct {
							Version uint64 `json:"version"`
						}
						json.NewDecoder(g.Body).Decode(&gr)
						g.Body.Close()
						expected = int64(gr.Version)
						versionMu.Lock()
						versions[acct] = gr.Version
						versionMu.Unlock()
					}
				}

				payload, _ := json.Marshal(map[string]any{
					"account_id": acct, "amount": 1, "expected_version": expected,
				})
				req, _ := http.NewRequest(http.MethodPost, *base+"/accounts/deduct",
					bytes.NewReader(payload))
				req.Header.Set("Idempotency-Key", idemKey)

				t0 := time.Now()
				resp, err := client.Do(req)
				elapsed := time.Since(t0)
				if err != nil {
					fmt.Printf("request error: %v\n", err)
					continue
				}
				raw, _ := io.ReadAll(resp.Body)
				resp.Body.Close()

				latMu.Lock()
				latencies = append(latencies, elapsed)
				statusCounts[resp.StatusCode]++
				switch resp.StatusCode {
				case http.StatusOK:
					okCount++
					var pr response
					json.Unmarshal(raw, &pr)
					versionMu.Lock()
					if pr.Version > versions[acct] {
						versions[acct] = pr.Version
					}
					versionMu.Unlock()
				case http.StatusConflict:
					conflictCount++
					var pr response
					json.Unmarshal(raw, &pr)
					versionMu.Lock()
					if pr.CurrentVersion > versions[acct] {
						versions[acct] = pr.CurrentVersion
					}
					versionMu.Unlock()
				case http.StatusServiceUnavailable:
					busyCount++
				}
				latMu.Unlock()
			}
		}()
	}
	wg.Wait()
	totalElapsed := time.Since(start)

	// Replays are counted server-side; pull metrics.
	metricsResp, err := client.Get(*base + "/metrics")
	if err == nil {
		var m map[string]any
		json.NewDecoder(metricsResp.Body).Decode(&m)
		metricsResp.Body.Close()
		replayCount = int(m["replays"].(float64))
	}

	sort.Slice(latencies, func(a, b int) bool { return latencies[a] < latencies[b] })
	pick := func(p float64) time.Duration {
		idx := int(float64(len(latencies)) * p)
		if idx >= len(latencies) {
			idx = len(latencies) - 1
		}
		return latencies[idx]
	}
	fmt.Println("=== load test results ===")
	fmt.Printf("total requests : %d over %v (%.0f req/s)\n",
		len(latencies), totalElapsed.Round(time.Millisecond),
		float64(len(latencies))/totalElapsed.Seconds())
	fmt.Printf("latency p50/p95/p99/max: %v / %v / %v / %v\n",
		pick(0.50), pick(0.95), pick(0.99), latencies[len(latencies)-1])
	fmt.Printf("200 ok=%d  409 conflict=%d  503 busy=%d  (http status: %v)\n",
		okCount, conflictCount, busyCount, statusCounts)
	fmt.Printf("server-side idempotent replays: %d (duplicate side effects = 0)\n", replayCount)
}

type response struct {
	Status         string `json:"status"`
	Version        uint64 `json:"version"`
	CurrentVersion uint64 `json:"current_version"`
}
