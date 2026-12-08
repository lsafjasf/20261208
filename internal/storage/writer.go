package storage

import (
	"encoding/json"
	"sync/atomic"
	"time"
)

// writerLoop is the sole mutator of records, dedup index and WAL. Serializing
// all commits makes the result of any schedule deterministic: submissions are
// applied in arrival order, each against the state left by the previous one.
func (s *Store) writerLoop() {
	defer s.wg.Done()
	for {
		select {
		case <-s.quit:
			return
		case first, ok := <-s.jobs:
			if !ok {
				return
			}
			batch := s.collectBatch(first)
			s.processBatch(batch)
		}
	}
}

// collectBatch gathers up to GroupMaxBatch jobs, waiting at most GroupMaxWait
// so a burst shares one fsync while each request's added wait stays bounded.
func (s *Store) collectBatch(first *job) []*job {
	batch := make([]*job, 0, s.cfg.GroupMaxBatch)
	batch = append(batch, first)
	deadline := time.NewTimer(s.cfg.GroupMaxWait)
	defer deadline.Stop()
	for len(batch) < s.cfg.GroupMaxBatch {
		select {
		case j, ok := <-s.jobs:
			if !ok {
				return batch
			}
			batch = append(batch, j)
		case <-deadline.C:
			return batch
		case <-s.quit:
			return batch
		}
	}
	return batch
}

// processBatch validates, persists and acknowledges one coalesced batch.
//
// State changes are computed into a per-batch overlay and only merged into the
// visible in-memory state after the whole batch has been fsync-durable. If the
// fsync fails nothing is visible and nothing is deduplicated, so a client retry
// re-executes exactly once against the unchanged committed state.
func (s *Store) processBatch(batch []*job) {
	started := time.Now()
	frames := make([][]byte, 0, len(batch)*2)
	results := make([]jobResult, len(batch))
	overlay := map[string]*record{}
	now := time.Now()

	// Fold duplicate in-flight idempotency keys: aliases share their leader so
	// the mutation is physically executed at most once.
	leadIndex := map[string]int{}
	for i, j := range batch {
		results[i].sharedWith = -1
		key := j.req.IdempotencyKey
		if lead, dup := leadIndex[key]; dup {
			results[i].sharedWith = lead
			continue
		}
		leadIndex[key] = i

		if stored, replay := s.lookupDedup(key, now); replay {
			var oc Outcome
			if err := json.Unmarshal(stored.outcome, &oc); err == nil {
				results[i] = jobResult{outcome: oc, replay: true, sharedWith: -1}
				atomic.AddInt64(&s.statReplays, 1)
				continue
			}
		}
		oc := s.execute(j.req, overlay)
		results[i] = jobResult{outcome: oc, sharedWith: -1}
		if oc.Status == "ok" {
			frames = append(frames, s.buildRecordFrame(j.req, oc))
		}
		frames = append(frames, s.buildDedupFrame(key, oc, now))
	}

	if len(frames) == 0 {
		s.ack(batch, results, started)
		return
	}
	if err := s.log.appendBatch(frames); err != nil {
		// Nothing in this batch is durable: fail every leader; aliases inherit
		// the leader below. The overlay is discarded, so retry is exactly-once.
		for i := range results {
			if results[i].sharedWith < 0 {
				results[i].err = err
			}
		}
		s.ack(batch, results, started)
		return
	}

	s.walBytes += int64(frameBytes(frames))
	s.lastSeq += uint64(len(frames))
	s.mergeOverlay(overlay)
	s.commitDedup(results, batch, now)
	s.ack(batch, results, started)
	s.maybeCompact(now)
}

func (s *Store) ack(batch []*job, results []jobResult, started time.Time) {
	for i, j := range batch {
		j.done <- s.resolve(results, i)
	}
	s.recordBatchStats(len(batch), time.Since(started))
}
