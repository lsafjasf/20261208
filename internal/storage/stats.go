package storage

import (
	"sort"
	"sync/atomic"
	"time"
)

// Stats is a point-in-time operational snapshot used for the /metrics
// endpoint and for verifying the latency/memory contracts in load tests.
type Stats struct {
	Commits        int64
	Replays        int64
	Conflicts      int64
	BusinessErrors int64
	RejectedBusy   int64
	DedupEntries   int
	Records        int
	WALBytes       int64
	QueueDepth     int
	P99Commit      time.Duration
	AvgCommit      time.Duration
}

const statRingSize = 2048

func (s *Store) noteRejected() {
	atomic.AddInt64(&s.statRejectedBusy, 1)
}

// recordBatchStats keeps a bounded ring of batch latency and size samples, so
// metrics memory is constant regardless of request volume.
func (s *Store) recordBatchStats(batchSize int, d time.Duration) {
	s.statMu.Lock()
	defer s.statMu.Unlock()
	s.statBatchSizes = appendRingInt(s.statBatchSizes, batchSize, statRingSize)
	s.statCommitLatency = appendRingDur(s.statCommitLatency, d, statRingSize)
}

func appendRingInt(ring []int, v, cap int) []int {
	if len(ring) < cap {
		return append(ring, v)
	}
	copy(ring, ring[1:])
	ring[cap-1] = v
	return ring
}

func appendRingDur(ring []time.Duration, v time.Duration, cap int) []time.Duration {
	if len(ring) < cap {
		return append(ring, v)
	}
	copy(ring, ring[1:])
	ring[cap-1] = v
	return ring
}

// Snapshot returns counters and bounded-ring latency percentiles.
func (s *Store) Snapshot() Stats {
	s.statMu.Lock()
	lat := append([]time.Duration(nil), s.statCommitLatency...)
	s.statMu.Unlock()

	var p99, avg time.Duration
	if len(lat) > 0 {
		sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
		idx := int(float64(len(lat)) * 0.99)
		if idx >= len(lat) {
			idx = len(lat) - 1
		}
		p99 = lat[idx]
		var sum time.Duration
		for _, d := range lat {
			sum += d
		}
		avg = sum / time.Duration(len(lat))
	}

	s.dedupMu.RLock()
	dedupEntries := len(s.dedup)
	s.dedupMu.RUnlock()
	s.mu.RLock()
	recordCount := len(s.records)
	s.mu.RUnlock()

	return Stats{
		Commits:        atomic.LoadInt64(&s.statCommits),
		Replays:        atomic.LoadInt64(&s.statReplays),
		Conflicts:      atomic.LoadInt64(&s.statConflicts),
		BusinessErrors: atomic.LoadInt64(&s.statBizErrors),
		RejectedBusy:   atomic.LoadInt64(&s.statRejectedBusy),
		DedupEntries:   dedupEntries,
		Records:        recordCount,
		WALBytes:       s.walBytes,
		QueueDepth:     len(s.jobs),
		P99Commit:      p99,
		AvgCommit:      avg,
	}
}
