package storage

import "time"

// maybeCompact bounds on-disk and in-memory growth. When the WAL passes the
// configured threshold, the writer produces a fresh snapshot containing all
// live records and non-expired idempotency entries, then rewrites the WAL to a
// single checkpoint frame. Compaction runs on the writer goroutine, so it never
// races commits; readers continue against the in-memory state throughout.
func (s *Store) maybeCompact(now time.Time) {
	if s.walBytes < s.cfg.CompactionWALBytes {
		return
	}
	s.mu.RLock()
	records := make(map[string]record, len(s.records))
	for k, rec := range s.records {
		if rec.deleted {
			continue
		}
		records[k] = record{
			key:     rec.key,
			version: rec.version,
			deleted: false,
			data:    append([]byte(nil), rec.data...),
		}
	}
	s.mu.RUnlock()

	s.dedupMu.Lock()
	dedup := make(map[string]dedupEntry, len(s.dedup))
	cutoff := now.UnixMilli()
	for k, e := range s.dedup {
		if e.expiresAt != 0 && e.expiresAt <= cutoff {
			delete(s.dedup, k)
			continue
		}
		dedup[k] = e
	}
	s.dedupOrder = s.dedupOrder[:0]
	for k := range s.dedup {
		s.dedupOrder = append(s.dedupOrder, k)
	}
	s.dedupMu.Unlock()

	seq := s.lastSeq
	if err := writeSnapshot(s.cfg.DataDir, seq, snapshotState{
		records: records,
		dedup:   dedup,
	}); err != nil {
		// Compaction is an optimization, not a correctness requirement. A
		// failure leaves the existing snapshot + full WAL replayable; the
		// threshold check will simply retry on the next commit.
		return
	}
	if err := s.log.rewrite(seq); err != nil {
		return
	}
	s.walBytes = int64(len(encodeFrame(frameCheckpoint, make([]byte, 8))))
}
