// Package deck implements the review-card study queue: completeness
// validation, duplicate merging, source-loss handling and progress snapshots.
package deck

import "time"

// CardStatus is the lifecycle state of a card in the study queue.
type CardStatus string

const (
	// StatusActive means every source reference is still valid and the card
	// is eligible for review scheduling.
	StatusActive CardStatus = "active"
	// StatusOrphaned means the referenced material was removed; review is
	// suspended but the full answer history is retained.
	StatusOrphaned CardStatus = "orphaned"
)

// Source points at the piece of course material a card was extracted from.
type Source struct {
	MaterialID string `json:"materialId"`
	Section    string `json:"section"`
	// Valid reflects the last reference check against the current materials.
	Valid bool `json:"valid"`
}

// Attempt is one recorded student answer. History is never deleted, even
// when the card becomes orphaned or is merged away.
type Attempt struct {
	At      time.Time `json:"at"`
	Given   string    `json:"given"`
	Correct bool      `json:"correct"`
}

// Progress is the review state of a card. It is preserved across course
// updates and card merges.
type Progress struct {
	// CardID is the card the answers were originally recorded against, so
	// snapshots stay attributable after a merge.
	CardID       string    `json:"cardId"`
	Due          time.Time `json:"due"`
	IntervalDays int       `json:"intervalDays"`
	Ease         float64   `json:"ease"`
	Attempts     []Attempt `json:"attempts"`
}

// Card is a review card that passed completeness validation.
type Card struct {
	ID      string `json:"id"`
	Concept string `json:"concept,omitempty"`
	Stem    string `json:"stem"`
	// AltStems keeps alternative phrasings folded in from duplicate cards.
	AltStems []string   `json:"altStems,omitempty"`
	Answer   string     `json:"answer"`
	Sources  []Source   `json:"sources"`
	Status   CardStatus `json:"status"`
	// MergeOf lists the card IDs folded into this one; empty otherwise.
	MergeOf []string `json:"mergeOf,omitempty"`
	// Progress holds every student answer, keyed by the originating card.
	Progress  []Progress `json:"progress"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// Candidate is a raw card produced by extraction, before completeness
// validation. Any of Stem/Answer/Sources may be missing.
type Candidate struct {
	ID      string
	Concept string
	Stem    string
	Answer  string
	Sources []Source
}

// Rejected records a candidate that could not enter the study queue and
// which required fields were missing.
type Rejected struct {
	CandidateID string   `json:"candidateId"`
	Missing     []string `json:"missing"`
	Reason      string   `json:"reason"`
}

// MergeRecord documents one duplicate merge and the sources retained.
type MergeRecord struct {
	KeptID     string   `json:"keptId"`
	MergedIDs  []string `json:"mergedIds"`
	Sources    []Source `json:"sources"`
	ConceptKey string   `json:"conceptKey"`
}

// OrphanRecord documents a card whose references went stale on a course
// update, including whether it was suspended outright.
type OrphanRecord struct {
	CardID      string   `json:"cardId"`
	LostSources []Source `json:"lostSources"`
	KeptSources []Source `json:"keptSources,omitempty"`
	Suspended   bool     `json:"suspended"`
	HistoryKept int      `json:"historyKept"`
}
