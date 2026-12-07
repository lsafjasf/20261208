package pipeline

import "github.com/lsafjasf/20261208/internal/model"

// recount derives the batch counters from the per-row outcomes so every
// terminal path stays consistent.
func recount(result *model.BatchResult) {
	var committed, quarantined, rejected int
	for _, rr := range result.RowResults {
		switch rr.Outcome {
		case model.OutcomeCommitted:
			committed++
		case model.OutcomeQuarantined:
			quarantined++
		case model.OutcomeRejected:
			rejected++
		}
	}
	result.Committed = committed
	result.Quarantined = quarantined
	result.Rejected = rejected
}
