package storage

import (
	"encoding/json"
	"time"
)

// ErrIdemLimit is returned when a brand-new idempotency key would push the
// durable retention index past its configured cap. Existing keys always
// continue to replay; the system chooses backpressure over dropping
// exactly-once protection, and periodic TTL expiry frees capacity.

// lookupDedup returns a stored terminal outcome for key, honoring TTL. The
// index is durable (snapshot + WAL), so restart does not weaken replay.
func (s *Store) lookupDedup(key string, now time.Time) (dedupEntry, bool) {
	s.dedupMu.RLock()
	e, ok := s.dedup[key]
	s.dedupMu.RUnlock()
	if !ok {
		return dedupEntry{}, false
	}
	if e.expiresAt != 0 && e.expiresAt <= now.UnixMilli() {
		s.dedupMu.Lock()
		if cur, still := s.dedup[key]; still && cur.expiresAt <= now.UnixMilli() {
			delete(s.dedup, key)
			s.dedupOrder = removeOrder(s.dedupOrder, key)
		}
		s.dedupMu.Unlock()
		return dedupEntry{}, false
	}
	return e, true
}

// admitKey decides whether a previously unseen key may start a new request.
// It never rejects a key that already has a stored outcome, so retries always
// pass; only genuinely new keys are backpressured at the retention cap.
func (s *Store) admitKey(key string) error {
	if s.cfg.DedupCacheEntries <= 0 {
		return nil
	}
	s.dedupMu.RLock()
	_, exists := s.dedup[key]
	size := len(s.dedup)
	s.dedupMu.RUnlock()
	if exists || size < s.cfg.DedupCacheEntries {
		return nil
	}
	return ErrIdemLimit
}

// commitDedup installs durable idempotency outcomes after the batch fsync has
// succeeded and purges any entries whose TTL has elapsed.
func (s *Store) commitDedup(results []jobResult, batch []*job, now time.Time) {
	s.dedupMu.Lock()
	defer s.dedupMu.Unlock()

	for i := range results {
		if results[i].sharedWith >= 0 || results[i].replay || results[i].err != nil {
			continue
		}
		key := batch[i].req.IdempotencyKey
		out, err := json.Marshal(results[i].outcome)
		if err != nil {
			results[i].err = err
			continue
		}
		expiry := int64(0)
		if s.cfg.DedupTTL > 0 {
			expiry = now.Add(s.cfg.DedupTTL).UnixMilli()
		}
		if _, exists := s.dedup[key]; !exists {
			s.dedupOrder = append(s.dedupOrder, key)
		}
		s.dedup[key] = dedupEntry{key: key, expiresAt: expiry, outcome: out}
	}

	// Only expired entries are ever removed while the process runs. Live
	// entries stay until TTL, which is what makes duplicate side effects
	// impossible during the full retention window.
	cutoff := now.UnixMilli()
	kept := s.dedupOrder[:0]
	for _, key := range s.dedupOrder {
		e, ok := s.dedup[key]
		if ok && e.expiresAt != 0 && e.expiresAt <= cutoff {
			delete(s.dedup, key)
			continue
		}
		kept = append(kept, key)
	}
	s.dedupOrder = kept
}

// resolve follows duplicate aliases to the leader's terminal result.
func (s *Store) resolve(results []jobResult, i int) jobResult {
	r := results[i]
	for r.sharedWith >= 0 {
		r = results[r.sharedWith]
	}
	return r
}

func (s *Store) buildRecordFrame(req MutateRequest, oc Outcome) []byte {
	return encodeFrame(frameRecord, encodeRecordPayload(record{
		key:     req.RecordKey,
		version: oc.Version,
		data:    oc.Data,
	}))
}

func (s *Store) buildDedupFrame(key string, oc Outcome, now time.Time) []byte {
	out, _ := json.Marshal(oc)
	expiry := int64(0)
	if s.cfg.DedupTTL > 0 {
		expiry = now.Add(s.cfg.DedupTTL).UnixMilli()
	}
	return encodeFrame(frameDedup, encodeDedupPayload(dedupEntry{
		key:       key,
		expiresAt: expiry,
		outcome:   out,
	}))
}

func frameBytes(frames [][]byte) int {
	n := 0
	for _, f := range frames {
		n += len(f)
	}
	return n
}

func removeOrder(order []string, key string) []string {
	out := order[:0]
	for _, k := range order {
		if k != key {
			out = append(out, k)
		}
	}
	return out
}
