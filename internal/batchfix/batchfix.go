package batchfix

import (
	"sort"

	"outlierreview/internal/domain"
)

// Outcome describes what happened to one candidate during a batch run.
type Outcome struct {
	RecordID string
	Action   string
	Detail   string
}

const (
	ActionFixed        = "fixed"
	ActionSkipped      = "skipped"
	ActionNoSuggestion = "no_suggestion"
)

// Run applies repairs only to unconfirmed candidates. Any record that carries
// a confirmation (kept real extreme, manually fixed, or deferred) is skipped
// immediately, so a genuine extreme event can never be auto-rewritten and
// corrupt downstream statistics.
func Run(state *domain.State, round int, now string) []Outcome {
	ids := make([]string, 0, len(state.Candidates))
	for id := range state.Candidates {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	outcomes := make([]Outcome, 0, len(ids))
	for _, id := range ids {
		if _, confirmed := state.Confirmations[id]; confirmed {
			// Defensive: a confirmed record should not be in the queue, but
			// the skip rule must hold even if state was hand-edited.
			outcomes = append(outcomes, Outcome{RecordID: id, Action: ActionSkipped, Detail: "already confirmed"})
			delete(state.Candidates, id)
			continue
		}

		cand := state.Candidates[id]
		if cand.Suggested == nil {
			outcomes = append(outcomes, Outcome{RecordID: id, Action: ActionNoSuggestion, Detail: "no safe correction basis"})
			continue
		}

		fix := domain.AppliedFix{
			RecordID: id,
			From:     cand.Value,
			To:       *cand.Suggested,
			Basis:    basis(cand.Reasons),
			Round:    round,
			At:       now,
		}
		state.AppliedFixes[id] = fix
		delete(state.Candidates, id)
		outcomes = append(outcomes, Outcome{
			RecordID: id,
			Action:   ActionFixed,
			Detail:   cand.Value.Raw + " -> " + cand.Suggested.Raw,
		})
	}
	state.UpdatedAt = now
	return outcomes
}

func basis(reasons []string) string {
	for _, r := range reasons {
		if r == domain.ReasonEvidenceRange {
			return "source evidence bound"
		}
	}
	for _, r := range reasons {
		if r == domain.ReasonMAD || r == domain.ReasonIQR {
			return "historical distribution fence"
		}
	}
	return "detection rule"
}
