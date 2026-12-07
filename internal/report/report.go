// Package report serializes the study-queue state into one JSON artifact:
// orphan decisions, duplicate-merge sources and progress snapshots live
// together so downstream tools can audit the full pipeline.
package report

import (
	"encoding/json"
	"io"
	"time"

	"reviewcards/internal/deck"
)

// ProgressSnapshot is the immutable view of one card's review state.
type ProgressSnapshot struct {
	CardID       string          `json:"cardId"`
	Status       deck.CardStatus `json:"status"`
	IntervalDays int             `json:"intervalDays"`
	Ease         float64         `json:"ease"`
	Due          time.Time       `json:"due"`
	AnswerCount  int             `json:"answerCount"`
	Attempts     []deck.Attempt  `json:"attempts"`
}

// Report is the on-disk JSON contract.
type Report struct {
	GeneratedAt        time.Time           `json:"generatedAt"`
	MaterialVersion    string              `json:"materialVersion"`
	StudyQueue         []deck.Card         `json:"studyQueue"`
	Rejected           []deck.Rejected     `json:"rejected,omitempty"`
	MergeSources       []deck.MergeRecord  `json:"mergeSources"`
	OrphanDecisions    []deck.OrphanRecord `json:"orphanDecisions"`
	RecomputedCardIDs  []string            `json:"recomputedCardIds"`
	ReactivatedCardIDs []string            `json:"reactivatedCardIds,omitempty"`
	ProgressSnapshots  []ProgressSnapshot  `json:"progressSnapshots"`
}

// Build assembles a report from the pipeline outputs.
func Build(version string, cards []deck.Card, rejected []deck.Rejected,
	merges []deck.MergeRecord, update deck.UpdateResult, now time.Time) Report {
	for i := range update.Cards {
		if update.Cards[i].Sources == nil {
			update.Cards[i].Sources = []deck.Source{}
		}
		if update.Cards[i].Progress == nil {
			update.Cards[i].Progress = []deck.Progress{}
		}
		for j := range update.Cards[i].Progress {
			if update.Cards[i].Progress[j].Attempts == nil {
				update.Cards[i].Progress[j].Attempts = []deck.Attempt{}
			}
		}
	}
	if merges == nil {
		merges = []deck.MergeRecord{}
	}
	if update.Orphans == nil {
		update.Orphans = []deck.OrphanRecord{}
	}
	return Report{
		GeneratedAt:        now,
		MaterialVersion:    version,
		StudyQueue:         update.Cards,
		Rejected:           rejected,
		MergeSources:       merges,
		OrphanDecisions:    update.Orphans,
		RecomputedCardIDs:  update.Recomputed,
		ReactivatedCardIDs: update.Reactivated,
		ProgressSnapshots:  Snapshots(update.Cards),
	}
}

// Snapshots extracts progress from every card, including orphaned ones,
// because suspension never clears answer history.
func Snapshots(cards []deck.Card) []ProgressSnapshot {
	snapshots := make([]ProgressSnapshot, 0, len(cards))
	for _, card := range cards {
		snap := ProgressSnapshot{CardID: card.ID, Status: card.Status}
		for _, progress := range card.Progress {
			snap.IntervalDays = progress.IntervalDays
			snap.Ease = progress.Ease
			snap.Due = progress.Due
			snap.Attempts = append(snap.Attempts, progress.Attempts...)
			snap.AnswerCount += len(progress.Attempts)
		}
		if snap.Attempts == nil {
			snap.Attempts = []deck.Attempt{}
		}
		snapshots = append(snapshots, snap)
	}
	return snapshots
}

// Write emits the report as indented JSON.
func (r Report) Write(w io.Writer) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(r)
}
