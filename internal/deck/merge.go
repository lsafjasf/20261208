package deck

import "sort"

// MergeDuplicates folds cards sharing the same Concept key into one card.
// The first card of each group survives; every source, alternative stem and
// student progress entry from the duplicates is retained. Student answers
// are copied verbatim and never rewritten or deleted.
func MergeDuplicates(cards []Card) ([]Card, []MergeRecord) {
	order := make([]string, 0, len(cards))
	groups := map[string][]Card{}
	for _, card := range cards {
		if _, seen := groups[card.Concept]; !seen {
			order = append(order, card.Concept)
		}
		groups[card.Concept] = append(groups[card.Concept], card)
	}

	merged := make([]Card, 0, len(order))
	var records []MergeRecord
	for _, concept := range order {
		group := groups[concept]
		kept := group[0]
		if len(group) == 1 {
			merged = append(merged, kept)
			continue
		}

		record := MergeRecord{ConceptKey: concept, KeptID: kept.ID}
		altSeen := map[string]bool{kept.Stem: true}
		srcSeen := map[string]bool{}
		for _, src := range kept.Sources {
			srcSeen[src.MaterialID+"\x00"+src.Section] = true
		}

		for _, other := range group[1:] {
			isDuplicate := !sameMaterial(kept.Sources, other.Sources)
			if isDuplicate {
				record.MergedIDs = append(record.MergedIDs, other.ID)
				kept.MergeOf = append(kept.MergeOf, other.ID)
			}
			if other.Stem != "" && !altSeen[other.Stem] {
				kept.AltStems = append(kept.AltStems, other.Stem)
				altSeen[other.Stem] = true
			}
			for _, stem := range other.AltStems {
				if !altSeen[stem] {
					kept.AltStems = append(kept.AltStems, stem)
					altSeen[stem] = true
				}
			}
			kept.Sources = appendSources(kept.Sources, other.Sources, srcSeen)
			kept.Progress = append(kept.Progress, other.Progress...)
		}
		kept.Sources = markSeenAndSort(kept.Sources, srcSeen)
		if len(record.MergedIDs) == 0 {
			merged = append(merged, kept)
			continue
		}
		record.Sources = append([]Source(nil), kept.Sources...)
		records = append(records, record)
		merged = append(merged, kept)
	}
	return merged, records
}

// sameMaterial reports whether two source sets share any material ID.
// Phrasing variants of one fact share their material and are folded into
// alternative stems rather than treated as cross-source duplicates.
func sameMaterial(a, b []Source) bool {
	for _, x := range a {
		for _, y := range b {
			if x.MaterialID == y.MaterialID {
				return true
			}
		}
	}
	return false
}

func appendSources(dst, extra []Source, seen map[string]bool) []Source {
	for _, src := range extra {
		key := src.MaterialID + "\x00" + src.Section
		if seen[key] {
			continue
		}
		seen[key] = true
		dst = append(dst, src)
	}
	return dst
}

func markSeenAndSort(sources []Source, seen map[string]bool) []Source {
	for _, src := range sources {
		seen[src.MaterialID+"\x00"+src.Section] = true
	}
	sort.SliceStable(sources, func(i, j int) bool {
		if sources[i].MaterialID != sources[j].MaterialID {
			return sources[i].MaterialID < sources[j].MaterialID
		}
		return sources[i].Section < sources[j].Section
	})
	return sources
}
