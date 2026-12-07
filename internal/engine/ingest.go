package engine

import (
	"sort"

	"outlierreview/internal/detect"
	"outlierreview/internal/domain"
	"outlierreview/internal/evidence"
)

// Ingest runs one review round over fresh records against the persisted state.
// It mutates state in place and returns the round report. The state itself is
// the durable record of original values and processing basis, so reopening it
// later still permits comparison with the previous round.
func Ingest(state *domain.State, records []domain.Record, now string) domain.RoundReport {
	report := domain.RoundReport{
		Round:        state.Round + 1,
		At:           now,
		TotalRecords: len(records),
		StatsByField: map[string]domain.StatsSnapshot{},
	}

	for _, field := range detect.Fields(records) {
		report.StatsByField[field] = detect.Snapshot(field, records)
	}

	sorted := append([]domain.Record(nil), records...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })

	for _, rec := range sorted {
		rec.Evidence = evidence.WithFingerprint(rec.Evidence)
		state.Records[rec.ID] = rec

		snap := report.StatsByField[rec.Field]
		result := detect.Evaluate(rec, snap)

		if conf, confirmed := state.Confirmations[rec.ID]; confirmed && conf.Active {
			if evidence.Changed(rec.Evidence, conf.EvidenceFP) {
				// Source evidence changed: the old conclusion can no longer be
				// kept automatically. Reopen the item but preserve the human
				// reason for the next review.
				conf.Active = false
				state.Confirmations[rec.ID] = conf
				if len(result.Reasons) > 0 {
					enqueue(state, result, snap, now, &report, true)
					report.Reopened = appendUnique(report.Reopened, rec.ID)
				}
			} else {
				report.ConfirmedSkipped = append(report.ConfirmedSkipped, rec.ID)
			}
			continue
		}

		if len(result.Reasons) == 0 {
			continue
		}
		enqueue(state, result, snap, now, &report, false)
	}

	state.Round = report.Round
	state.UpdatedAt = now
	state.History = append(state.History, report)
	return report
}

func enqueue(state *domain.State, result detect.Result, snap domain.StatsSnapshot, now string, report *domain.RoundReport, requeue bool) {
	id := result.Record.ID
	if existing, ok := state.Candidates[id]; ok {
		existing.LastSeen = now
		existing.TimesSeen++
		existing.Reasons = mergeReasons(existing.Reasons, result.Reasons)
		existing.Stats = snap
		existing.Evidence = result.Record.Evidence
		existing.Suggested = result.Suggested
		existing.Requeued = existing.Requeued || requeue
		state.Candidates[id] = existing
		report.CarriedCandidates = append(report.CarriedCandidates, id)
		if requeue {
			report.Requeued = appendUnique(report.Requeued, id)
		}
		return
	}

	cand := domain.Candidate{
		RecordID:  id,
		Field:     result.Record.Field,
		Value:     result.Record.Original,
		Reasons:   result.Reasons,
		Stats:     snap,
		Evidence:  result.Record.Evidence,
		Suggested: result.Suggested,
		FirstSeen: now,
		LastSeen:  now,
		TimesSeen: 1,
		Requeued:  requeue,
	}
	state.Candidates[id] = cand
	report.NewCandidates = append(report.NewCandidates, id)
	if requeue {
		report.Requeued = appendUnique(report.Requeued, id)
	}
}

func mergeReasons(existing, incoming []string) []string {
	seen := map[string]bool{}
	merged := make([]string, 0, len(existing)+len(incoming))
	for _, r := range append(append([]string{}, existing...), incoming...) {
		if !seen[r] {
			seen[r] = true
			merged = append(merged, r)
		}
	}
	sort.Strings(merged)
	return merged
}

func appendUnique(list []string, id string) []string {
	for _, v := range list {
		if v == id {
			return list
		}
	}
	return append(list, id)
}
