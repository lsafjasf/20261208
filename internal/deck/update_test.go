package deck

import (
	"testing"
	"time"
)

func fixedNow() time.Time {
	return time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
}

func cardWithSources(id string, status CardStatus, sources ...Source) Card {
	return Card{
		ID:       id,
		Concept:  id,
		Stem:     "q",
		Answer:   "a",
		Status:   status,
		Sources:  sources,
		Progress: []Progress{{CardID: id, Attempts: []Attempt{{Given: "kept"}, {Given: "kept2"}}}},
	}
}

func TestUpdateSuspendsFullyOrphanedCardAndKeepsHistory(t *testing.T) {
	card := cardWithSources("c1", StatusActive, Source{MaterialID: "gone", Section: "s", Valid: true})
	idx := RefIndex{"alive": {"s": true}}

	result := UpdateReferences([]Card{card}, idx, fixedNow())
	got := result.Cards[0]

	if got.Status != StatusOrphaned {
		t.Fatalf("status = %q, want orphaned", got.Status)
	}
	if len(got.Sources) != 0 {
		t.Fatalf("stale source retained: %+v", got.Sources)
	}
	if len(got.Progress[0].Attempts) != 2 {
		t.Fatal("review history was cleared on orphaning")
	}
	if len(result.Orphans) != 1 || !result.Orphans[0].Suspended || result.Orphans[0].HistoryKept != 2 {
		t.Fatalf("orphan record = %+v", result.Orphans)
	}
	if len(result.Recomputed) != 1 || result.Recomputed[0] != "c1" {
		t.Fatalf("recomputed = %v", result.Recomputed)
	}
}

func TestUpdateLeavesReferencedCardsUntouched(t *testing.T) {
	card := cardWithSources("c1", StatusActive, Source{MaterialID: "alive", Section: "s", Valid: true})
	original := card
	idx := RefIndex{"alive": {"s": true}}

	result := UpdateReferences([]Card{card}, idx, fixedNow())

	if len(result.Recomputed) != 0 || len(result.Orphans) != 0 {
		t.Fatalf("valid card was recomputed: %+v", result)
	}
	if result.Cards[0].UpdatedAt != original.UpdatedAt {
		t.Fatal("untouched card was modified")
	}
}

func TestUpdatePartialLossKeepsCardActive(t *testing.T) {
	card := cardWithSources("c1", StatusActive,
		Source{MaterialID: "alive", Section: "s1", Valid: true},
		Source{MaterialID: "gone", Section: "s2", Valid: true},
	)
	idx := RefIndex{"alive": {"s1": true}}

	result := UpdateReferences([]Card{card}, idx, fixedNow())
	got := result.Cards[0]

	if got.Status != StatusActive {
		t.Fatalf("status = %q, want active with surviving source", got.Status)
	}
	if len(got.Sources) != 1 || got.Sources[0].MaterialID != "alive" {
		t.Fatalf("surviving sources = %+v", got.Sources)
	}
	if result.Orphans[0].Suspended {
		t.Fatal("partial loss must not suspend the card")
	}
}

func TestUpdateReactivatesCardWhenSourceReturns(t *testing.T) {
	card := cardWithSources("c1", StatusOrphaned, Source{MaterialID: "back", Section: "s", Valid: true})
	idx := RefIndex{"back": {"s": true}}

	result := UpdateReferences([]Card{card}, idx, fixedNow())

	if result.Cards[0].Status != StatusActive {
		t.Fatalf("status = %q, want reactivated", result.Cards[0].Status)
	}
	if len(result.Reactivated) != 1 || result.Reactivated[0] != "c1" {
		t.Fatalf("reactivated = %v", result.Reactivated)
	}
	if len(result.Cards[0].Progress[0].Attempts) != 2 {
		t.Fatal("history must survive reactivation")
	}
}
