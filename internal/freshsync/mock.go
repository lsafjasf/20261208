package freshsync

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type FetchResult struct {
	Payload FetchPayload
	Delay   time.Duration
}

type Fetcher interface {
	Fetch(ctx context.Context, sourceID string) (FetchResult, error)
}

type MockFetcher struct {
	mu       sync.RWMutex
	payloads map[string]FetchPayload
	delays   map[string]time.Duration
}

func NewMockFetcher(payloads ...FetchPayload) *MockFetcher {
	fetcher := &MockFetcher{
		payloads: make(map[string]FetchPayload),
		delays:   make(map[string]time.Duration),
	}
	for _, payload := range payloads {
		fetcher.payloads[payload.SourceID] = payload
	}
	return fetcher
}

func (m *MockFetcher) SetPayload(payload FetchPayload) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.payloads[payload.SourceID] = payload
}

func (m *MockFetcher) SetDelay(sourceID string, delay time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.delays[sourceID] = delay
}

func (m *MockFetcher) ClearDelay(sourceID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.delays, sourceID)
}

func (m *MockFetcher) Fetch(ctx context.Context, sourceID string) (FetchResult, error) {
	m.mu.RLock()
	payload, registered := m.payloads[sourceID]
	delay := m.delays[sourceID]
	m.mu.RUnlock()

	if !registered {
		return FetchResult{}, fmt.Errorf("mock source %q is not registered", sourceID)
	}

	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return FetchResult{Payload: payload, Delay: delay},
				fmt.Errorf("mock source %q delayed %s: %w", sourceID, delay, ctx.Err())
		}
	}

	return FetchResult{Payload: payload, Delay: delay}, nil
}
