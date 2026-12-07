// Package pipeline wires the mock extractor, completeness gate, duplicate
// merge, course-update recheck and JSON report into one runnable flow.
package pipeline

import (
	"io"
	"time"

	"reviewcards/internal/deck"
	"reviewcards/internal/material"
	"reviewcards/internal/report"
)

// Run executes the full pipeline against the supplied material versions.
// v1 establishes the study queue with student progress; v2 is the course
// update whose removed sections trigger orphan handling.
func Run(v1, v2 []material.Material, now time.Time, w io.Writer) error {
	extraction := material.Extract(v1, "v1")
	cards, rejected := deck.ValidateBatch(extraction.Candidates)

	cards = simulateStudentAnswers(cards, now)

	cards = mergeInNewFacts(cards, v2)
	merged, merges := deck.MergeDuplicates(cards)
	v2Index := material.BuildRefIndex(v2)
	update := deck.UpdateReferences(merged, v2Index, now)

	return report.Build("v2", update.Cards, rejected, merges, update, now).Write(w)
}

// simulateStudentAnswers records deterministic review history so progress
// snapshots have realistic data before any merge or source loss happens.
func simulateStudentAnswers(cards []deck.Card, now time.Time) []deck.Card {
	for i := range cards {
		interval := 1 + (i % 4)
		cards[i].Progress = []deck.Progress{{
			CardID:       cards[i].ID,
			Due:          now.AddDate(0, 0, interval),
			IntervalDays: interval,
			Ease:         2.30 + float64(i%3)*0.15,
			Attempts: []deck.Attempt{
				{At: now.Add(-time.Duration(48-i*6) * time.Hour), Given: "首次作答", Correct: i%2 == 0},
				{At: now.Add(-time.Duration(24-i*3) * time.Hour), Given: "复习作答", Correct: true},
			},
		}}
		cards[i].UpdatedAt = now
	}
	return cards
}

// mergeInNewFacts extracts v2-only concepts and appends them as validated
// cards, mimicking an incremental course update without disturbing existing
// cards or their progress.
func mergeInNewFacts(existing []deck.Card, v2 []material.Material) []deck.Card {
	known := map[string]bool{}
	for _, card := range existing {
		known[card.Concept] = true
	}
	extraction := material.Extract(v2, "v2")
	out := append([]deck.Card(nil), existing...)
	for _, candidate := range extraction.Candidates {
		if known[candidate.Concept] {
			continue
		}
		card, _, ok := deck.Validate(candidate)
		if ok {
			out = append(out, card)
		}
	}
	return out
}
