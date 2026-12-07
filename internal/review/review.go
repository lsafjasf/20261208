package review

import (
	"errors"
	"fmt"

	"outlierreview/internal/domain"
)

var (
	ErrNotCandidate = errors.New("record is not in the candidate queue")
	ErrNoReason     = errors.New("a human reason is required")
)

// Confirm records a human decision for one candidate. The candidate leaves the
// queue, but its original value and the evidence basis are preserved in the
// state so later rounds can reopen it if the source evidence changes.
func Confirm(state *domain.State, recordID, decision, reason string, now string) (domain.Confirmation, error) {
	cand, ok := state.Candidates[recordID]
	if !ok {
		return domain.Confirmation{}, fmt.Errorf("%w: %s", ErrNotCandidate, recordID)
	}
	if reason == "" {
		return domain.Confirmation{}, fmt.Errorf("%w: %s", ErrNoReason, recordID)
	}

	conf := domain.Confirmation{
		RecordID:       recordID,
		Decision:       decision,
		Reason:         reason,
		ConfirmedValue: cand.Value,
		EvidenceFP:     cand.Evidence.Fingerprint,
		At:             now,
		Active:         true,
	}
	state.Confirmations[recordID] = conf
	delete(state.Candidates, recordID)
	state.UpdatedAt = now
	return conf, nil
}

// ValidDecision checks a CLI-supplied decision.
func ValidDecision(decision string) bool {
	switch decision {
	case domain.DecisionKeep, domain.DecisionFix, domain.DecisionDefer:
		return true
	default:
		return false
	}
}
