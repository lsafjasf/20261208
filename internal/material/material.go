// Package material provides local mock course materials and the extractor
// that turns facts inside them into raw review-card candidates.
package material

import "reviewcards/internal/deck"

const digits = "0123456789"

// Fact is one extractable unit of knowledge inside a section. Phrasings
// hold the different ways the same question can be asked.
type Fact struct {
	Concept   string
	Answer    string
	Phrasings []string
}

// Section groups facts under a stable heading used as a card source.
type Section struct {
	ID      string
	Heading string
	Facts   []Fact
}

// Material is one versioned course document.
type Material struct {
	ID       string
	Title    string
	Version  string
	Sections []Section
}

// Ref builds a source reference pointing at a section of this material.
func (m Material) Ref(sectionID string) deck.Source {
	return deck.Source{MaterialID: m.ID, Section: sectionID, Valid: true}
}

// BuildRefIndex returns the live-reference index for the given materials.
func BuildRefIndex(materials []Material) deck.RefIndex {
	idx := deck.RefIndex{}
	for _, m := range materials {
		sections := map[string]bool{}
		for _, s := range m.Sections {
			sections[s.ID] = true
		}
		idx[m.ID] = sections
	}
	return idx
}

// Extraction is the raw extractor output. Candidates have not yet passed
// completeness validation.
type Extraction struct {
	MaterialVersion string
	Candidates      []deck.Candidate
}

// Extract walks every material and emits one candidate per fact. A fact can
// deliberately omit its answer or phrasings so that the downstream
// completeness check has incomplete cases to reject.
func Extract(materials []Material, version string) Extraction {
	out := Extraction{MaterialVersion: version}
	seq := 0
	for _, m := range materials {
		for _, section := range m.Sections {
			ref := m.Ref(section.ID)
			for _, fact := range section.Facts {
				seq++
				candidate := deck.Candidate{
					ID:      candidateID(seq),
					Concept: fact.Concept,
					Answer:  fact.Answer,
					Sources: []deck.Source{ref},
				}
				if len(fact.Phrasings) == 0 {
					// No phrasings: emit a stem-less candidate so the
					// completeness gate records the missing field.
					out.Candidates = append(out.Candidates, candidate)
					continue
				}
				for phrasingIdx, phrasing := range fact.Phrasings {
					c := candidate
					c.ID = candidate.ID + "-p" + itoa(phrasingIdx+1)
					c.Stem = phrasing
					out.Candidates = append(out.Candidates, c)
				}
			}
		}
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = digits[n%10]
		n /= 10
	}
	return string(buf[i:])
}

func candidateID(seq int) string {
	id := "cand-"
	n := seq
	if n == 0 {
		return id + "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = digits[n%10]
		n /= 10
	}
	return id + string(buf[i:])
}
