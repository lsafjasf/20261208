package engine

import (
	"fmt"
	"time"

	"faultrca/internal/domain"
	"faultrca/internal/replay"
	"faultrca/internal/store"
)

// ingest merges incoming records into the state. Records whose event time is
// older than the newest already-known event are treated as backfilled
// late arrivals and get an explanatory JSON backfill entry.
func (e *Engine) ingest(st *store.State, incoming []domain.LogRecord, round int, now time.Time) (
	[]domain.LogRecord, []domain.BackfillRecord, error,
) {
	known := map[string]bool{}
	var latest time.Time
	for _, rec := range st.Logs {
		known[rec.ID] = true
		if rec.OccurredAt.After(latest) {
			latest = rec.OccurredAt
		}
	}
	// The very first ingestion establishes the event-time baseline; without an
	// existing event horizon there is nothing to be "late" against.
	initialIngest := latest.IsZero()

	var backfills []domain.BackfillRecord
	for _, rec := range incoming {
		if known[rec.ID] {
			continue
		}
		if rec.OccurredAt.IsZero() {
			return nil, nil, fmt.Errorf("record %s has zero occurred_at", rec.ID)
		}
		rec.IngestedAt = now
		if !initialIngest && rec.OccurredAt.Before(latest) {
			backfills = append(backfills, domain.BackfillRecord{
				ID:         fmt.Sprintf("bf-%d-%s", round, rec.ID),
				RecordID:   rec.ID,
				Key:        keyOf(rec),
				OccurredAt: rec.OccurredAt,
				IngestedAt: now,
				Origin:     "late_arrival",
				BatchID:    rec.BatchID,
				Round:      round,
			})
		}
		st.Logs = append(st.Logs, rec)
		known[rec.ID] = true
		if rec.OccurredAt.After(latest) {
			latest = rec.OccurredAt
		}
	}
	st.Backfills = append(st.Backfills, backfills...)
	return st.Logs, backfills, nil
}

// replayAnomalies runs the local mock once per newly anomalous batch and
// appends its synthetic records as backfilled evidence.
func (e *Engine) replayAnomalies(st *store.State, round int, now time.Time) (
	[]string, []domain.LogRecord, []domain.BackfillRecord, error,
) {
	counts := replay.IsAnomalousBatch(
		batchCounts(st.Logs), e.cfg.AnomalyMinHits)

	var batches []string
	var records []domain.LogRecord
	var backfills []domain.BackfillRecord
	known := map[string]bool{}
	for _, rec := range st.Logs {
		known[rec.ID] = true
	}

	for batchID, anomalous := range counts {
		if !anomalous {
			continue
		}
		if _, done := st.ReplayedBatches[batchID]; done {
			continue
		}
		batches = append(batches, batchID)
		synthetic := e.replayer.Replay(batchID, st.Logs, now)
		var added int
		for _, rec := range synthetic {
			if known[rec.ID] {
				continue
			}
			records = append(records, rec)
			st.Logs = append(st.Logs, rec)
			known[rec.ID] = true
			added++
			backfills = append(backfills, domain.BackfillRecord{
				ID:         fmt.Sprintf("bf-%d-%s", round, rec.ID),
				RecordID:   rec.ID,
				Key:        keyOf(rec),
				OccurredAt: rec.OccurredAt,
				IngestedAt: now,
				Origin:     "mock_replay",
				BatchID:    batchID,
				Round:      round,
			})
		}
		st.ReplayedBatches[batchID] = now
	}
	st.Backfills = append(st.Backfills, backfills...)
	return batches, records, backfills, nil
}

func batchCounts(records []domain.LogRecord) map[string]int {
	out := map[string]int{}
	for _, rec := range records {
		out[rec.BatchID]++
	}
	return out
}

// previousCounts extracts per-candidate evidence counts from the latest
// stored version so we can tell whether new evidence arrived.
func previousCounts(st *store.State) map[domain.CandidateKey]int {
	out := map[domain.CandidateKey]int{}
	if len(st.Versions) == 0 {
		return out
	}
	for _, c := range st.Versions[len(st.Versions)-1].Candidates {
		out[c.Key] = c.Count
	}
	return out
}

func activeExclusions(items []domain.Exclusion) map[domain.CandidateKey]domain.Exclusion {
	out := map[domain.CandidateKey]domain.Exclusion{}
	for _, exc := range items {
		if exc.Active {
			out[exc.Key] = exc
		}
	}
	return out
}

// deactivateExclusion closes the active exclusion for key while preserving its
// rationale. Closed records stay on disk for future audits.
func (e *Engine) deactivateExclusion(st *store.State, key domain.CandidateKey, note string, now time.Time) {
	for i := range st.Exclusions {
		if st.Exclusions[i].Key == key && st.Exclusions[i].Active {
			st.Exclusions[i].Active = false
			st.Exclusions[i].ReIncludedAt = now
			st.Exclusions[i].NewEvidence = note
		}
	}
}

// assignHypotheses marks the highest-scoring eligible candidate per fault code
// as the current root-cause hypothesis; others are merely suppressed.
func assignHypotheses(candidates []domain.Candidate, statuses map[domain.CandidateKey]string) {
	leaders := map[string]bool{}
	for _, c := range candidates {
		if c.Excluded {
			continue
		}
		if statuses[c.Key] == domain.StatusLowSample {
			continue
		}
		if !leaders[c.Key.FaultCode] {
			leaders[c.Key.FaultCode] = true
			statuses[c.Key] = domain.StatusRootCause
		} else if statuses[c.Key] != domain.StatusReincluded {
			statuses[c.Key] = domain.StatusSuppressed
		}
	}
}

// previousLeaders maps each fault code to its leading candidate key in the
// most recent stored analysis version.
func previousLeaders(st *store.State) map[string]domain.CandidateKey {
	out := map[string]domain.CandidateKey{}
	if len(st.Versions) == 0 {
		return out
	}
	latest := st.Versions[len(st.Versions)-1]
	seen := map[string]bool{}
	for _, c := range latest.Candidates {
		// Candidates are stored in deterministic score order; the first
		// eligible (not excluded, not low-sample) one per fault code led.
		if c.Excluded || c.Count < latest.LowSampleMin || seen[c.Key.FaultCode] {
			continue
		}
		seen[c.Key.FaultCode] = true
		out[c.Key.FaultCode] = c.Key
	}
	return out
}

// detectHypothesisMoves compares this round's leaders with the previous
// round's leaders. Exclusion rationales stay on disk regardless of the move.
func detectHypothesisMoves(
	st *store.State,
	candidates []domain.Candidate,
	statuses map[domain.CandidateKey]string,
	round int,
	now time.Time,
) []domain.HypothesisChange {
	current := map[string]domain.CandidateKey{}
	for _, c := range candidates {
		if statuses[c.Key] == domain.StatusRootCause {
			current[c.Key.FaultCode] = c.Key
		}
	}

	prev := previousLeaders(st)
	if len(prev) == 0 {
		var changes []domain.HypothesisChange
		for fault, key := range current {
			changes = append(changes, domain.HypothesisChange{
				Round:      round,
				FaultCode:  fault,
				To:         key,
				Reason:     "initial root-cause hypothesis",
				ObservedAt: now,
			})
		}
		return changes
	}

	var changes []domain.HypothesisChange
	// Moves: a fault code changed which candidate leads it.
	for fault, old := range prev {
		newKey, ok := current[fault]
		if ok && newKey != old {
			changes = append(changes, domain.HypothesisChange{
				Round: round, FaultCode: fault, From: old, To: newKey,
				Reason:     "root-cause hypothesis moved after exclusion or new evidence",
				ObservedAt: now,
			})
		}
	}
	// Introductions: a fault code with no prior leader now has one.
	for fault, key := range current {
		if _, existed := prev[fault]; !existed {
			changes = append(changes, domain.HypothesisChange{
				Round: round, FaultCode: fault, To: key,
				Reason:     "new root-cause hypothesis identified",
				ObservedAt: now,
			})
		}
	}
	return changes
}

func keyOf(rec domain.LogRecord) domain.CandidateKey {
	return domain.CandidateKey{
		DeviceID:  rec.DeviceID,
		BatchID:   rec.BatchID,
		Shift:     rec.Shift,
		FaultCode: rec.FaultCode,
	}
}
