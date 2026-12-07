package deck

import "time"

// RefIndex is the set of references that still exist in the current course
// materials, keyed by material ID and section.
type RefIndex map[string]map[string]bool

// Has reports whether a reference still points at live material.
func (r RefIndex) Has(materialID, section string) bool {
	sections, ok := r[materialID]
	return ok && sections[section]
}

// UpdateResult summarizes one course update run.
type UpdateResult struct {
	Cards       []Card         `json:"cards"`
	Orphans     []OrphanRecord `json:"orphans"`
	Recomputed  []string       `json:"recomputedCardIds"`
	Reactivated []string       `json:"reactivatedCardIds"`
}

// UpdateReferences rechecks every card against the live materials. Only
// cards with at least one stale reference are recomputed; untouched cards
// (and their progress) are returned unchanged. A card that loses every
// source is suspended with StatusOrphaned while its full attempt history is
// retained; a card with some surviving sources keeps reviewing.
func UpdateReferences(cards []Card, idx RefIndex, now time.Time) UpdateResult {
	result := UpdateResult{Cards: make([]Card, 0, len(cards))}
	for _, card := range cards {
		lost, kept := partitionSources(card.Sources, idx)
		if len(lost) == 0 && card.Status != StatusOrphaned {
			result.Cards = append(result.Cards, card)
			continue
		}

		result.Recomputed = append(result.Recomputed, card.ID)
		card.UpdatedAt = now
		card.Sources = kept
		if card.Sources == nil {
			card.Sources = []Source{}
		}

		if len(kept) == 0 {
			card.Status = StatusOrphaned
			result.Orphans = append(result.Orphans, OrphanRecord{
				CardID:      card.ID,
				LostSources: lost,
				Suspended:   true,
				HistoryKept: countAttempts(card.Progress),
			})
		} else if card.Status == StatusOrphaned {
			card.Status = StatusActive
			result.Reactivated = append(result.Reactivated, card.ID)
			result.Orphans = append(result.Orphans, OrphanRecord{
				CardID:      card.ID,
				LostSources: lost,
				KeptSources: kept,
				Suspended:   false,
				HistoryKept: countAttempts(card.Progress),
			})
		} else {
			result.Orphans = append(result.Orphans, OrphanRecord{
				CardID:      card.ID,
				LostSources: lost,
				KeptSources: kept,
				Suspended:   false,
				HistoryKept: countAttempts(card.Progress),
			})
		}
		result.Cards = append(result.Cards, card)
	}
	return result
}

func partitionSources(sources []Source, idx RefIndex) (lost, kept []Source) {
	for _, src := range sources {
		if idx.Has(src.MaterialID, src.Section) {
			src.Valid = true
			kept = append(kept, src)
		} else {
			src.Valid = false
			lost = append(lost, src)
		}
	}
	return lost, kept
}

func countAttempts(progress []Progress) int {
	total := 0
	for _, p := range progress {
		total += len(p.Attempts)
	}
	return total
}
