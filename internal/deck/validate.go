package deck

import "strings"

// Validate enforces the entry rule: a card may only enter the study queue
// when it has a stem, an answer and at least one usable source reference.
// Candidates failing the rule are returned as Rejected records rather than
// dropped silently.
func Validate(c Candidate) (Card, Rejected, bool) {
	missing := missingFields(c)
	if len(missing) > 0 {
		return Card{}, Rejected{
			CandidateID: c.ID,
			Missing:     missing,
			Reason:      "incomplete card: stem, answer and source are all required",
		}, false
	}

	sources := make([]Source, len(c.Sources))
	copy(sources, c.Sources)
	for i := range sources {
		sources[i].Valid = true
	}

	card := Card{
		ID:      c.ID,
		Concept: c.Concept,
		Stem:    strings.TrimSpace(c.Stem),
		Answer:  strings.TrimSpace(c.Answer),
		Sources: sources,
		Status:  StatusActive,
	}
	return card, Rejected{}, true
}

func missingFields(c Candidate) []string {
	var missing []string
	if strings.TrimSpace(c.Stem) == "" {
		missing = append(missing, "stem")
	}
	if strings.TrimSpace(c.Answer) == "" {
		missing = append(missing, "answer")
	}
	if len(c.Sources) == 0 {
		missing = append(missing, "source")
		return missing
	}
	usable := false
	for _, s := range c.Sources {
		if strings.TrimSpace(s.MaterialID) != "" && strings.TrimSpace(s.Section) != "" {
			usable = true
			break
		}
	}
	if !usable {
		missing = append(missing, "source")
	}
	return missing
}

// ValidateBatch applies Validate to every candidate, partitioning them into
// accepted cards and rejection records while preserving input order.
func ValidateBatch(candidates []Candidate) ([]Card, []Rejected) {
	cards := make([]Card, 0, len(candidates))
	var rejected []Rejected
	for _, candidate := range candidates {
		card, rec, ok := Validate(candidate)
		if ok {
			cards = append(cards, card)
		} else {
			rejected = append(rejected, rec)
		}
	}
	return cards, rejected
}
