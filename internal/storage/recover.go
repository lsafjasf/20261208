package storage

import (
	"encoding/binary"
	"os"
)

func ensureDataDir(dir string) error {
	return os.MkdirAll(dir, 0o700)
}

// recoverWAL reapplies only frames not already captured by the snapshot, which
// also makes the "snapshot durable but WAL rewrite not finished" crash window
// idempotent.
//
// Two log shapes are possible:
//   - A pre-compaction log has no checkpoint: record/dedup frames are numbered
//     positionally from 1, and frames with position <= snapSeq are skipped.
//   - A post-compaction log starts with a checkpoint carrying snapSeq; only
//     frames after that checkpoint (the newer commits) are applied.
//
// A torn tail is truncated once, so repeated restarts converge on one state.
func (s *Store) recoverWAL(snapSeq uint64) error {
	frames, lastGood, err := s.log.replayFrames()
	if err != nil {
		return err
	}
	info, err := os.Stat(s.log.path())
	if err != nil {
		return err
	}
	if info.Size() != lastGood {
		if err := s.log.truncateTail(lastGood); err != nil {
			return err
		}
	}

	seq := snapSeq
	positional := uint64(0)
	checkpointSeen := false
	for _, fr := range frames {
		switch fr.typ {
		case frameCheckpoint:
			checkpointSeen = true
			if len(fr.payload) >= 8 {
				cp := binary.BigEndian.Uint64(fr.payload)
				if cp > seq {
					seq = cp
				}
			}
		case frameRecord:
			positional++
			if !checkpointSeen && positional <= snapSeq {
				continue
			}
			rec, rerr := decodeRecordPayload(fr.payload)
			if rerr != nil {
				return rerr
			}
			seq++
			r := rec
			if r.deleted {
				delete(s.records, r.key)
			} else {
				s.records[r.key] = &r
			}
		case frameDedup:
			positional++
			if !checkpointSeen && positional <= snapSeq {
				continue
			}
			e, eerr := decodeDedupPayload(fr.payload)
			if eerr != nil {
				return eerr
			}
			seq++
			if _, exists := s.dedup[e.key]; !exists {
				s.dedupOrder = append(s.dedupOrder, e.key)
			}
			s.dedup[e.key] = e
		}
	}
	s.lastSeq = seq
	s.walBytes = lastGood
	return nil
}
