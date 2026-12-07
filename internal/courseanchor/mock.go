package courseanchor

import (
	"fmt"
	"sort"
)

const baseSeed = 40047

func BuildCandidates(course Course, generatedAt string) (CandidateSet, error) {
	if err := ValidateCourse(course); err != nil {
		return CandidateSet{}, err
	}

	glossary, fingerprint, err := courseGlossary(course)
	if err != nil {
		return CandidateSet{}, err
	}

	set := CandidateSet{
		SchemaVersion:       SchemaVersion,
		CourseID:            course.CourseID,
		GeneratedAt:         generatedAt,
		Generator:           Generator,
		Seed:                baseSeed,
		GlossaryFingerprint: fingerprint,
	}

	for index, level := range readingLevels {
		candidate, err := buildCandidate(course, level, glossary, fingerprint, baseSeed+index, generatedAt)
		if err != nil {
			return CandidateSet{}, err
		}
		set.Candidates = append(set.Candidates, candidate)
	}
	return set, nil
}

func buildCandidate(course Course, level ReadingLevel, glossary []Term, fingerprint string, seed int, generatedAt string) (Candidate, error) {
	texts, ok := rewriteTexts[level.ID]
	if !ok {
		return Candidate{}, fmt.Errorf("no local mock rewrite rules for level %q", level.ID)
	}

	c := Candidate{
		SchemaVersion:       SchemaVersion,
		ID:                  "cand-" + level.ID,
		CourseID:            course.CourseID,
		ReadingLevel:        level,
		Generator:           Generator,
		Seed:                seed,
		GeneratedAt:         generatedAt,
		GlossaryFingerprint: fingerprint,
		Glossary:            cloneTerms(glossary),
	}

	for _, segment := range course.Segments {
		text, exists := texts[segment.ID]
		if !exists {
			return Candidate{}, fmt.Errorf("level %q has no rewrite for segment %q", level.ID, segment.ID)
		}
		mapping := Mapping{
			SourceSegmentID:    segment.ID,
			CandidateSegmentID: "cseg-" + level.ID + "-" + segment.ID,
			Order:              segment.Order,
			Text:               text,
			AnchorIDs:          cloneStrings(segment.AnchorIDs),
			TermIDs:            cloneStrings(segment.TermIDs),
			PreservedTokens:    preservedTokens(course, segment),
			Transformations: []string{
				"locked-anchor-tokens",
				level.ID + "-" + transformationSuffixes[segment.ID],
				level.ID + "-sentence-mode",
			},
		}
		c.Mappings = append(c.Mappings, mapping)
	}
	return c, nil
}

func courseGlossary(course Course) ([]Term, string, error) {
	terms := cloneTerms(course.Terms)
	sort.Slice(terms, func(i, j int) bool { return terms[i].ID < terms[j].ID })
	fingerprint, err := Fingerprint(terms)
	if err != nil {
		return nil, "", err
	}
	return terms, fingerprint, nil
}

func preservedTokens(course Course, segment Segment) []string {
	tokens := make(map[string]struct{})
	anchorByID := make(map[string]Anchor, len(course.Anchors))
	for _, anchor := range course.Anchors {
		anchorByID[anchor.ID] = anchor
	}
	for _, anchorID := range segment.AnchorIDs {
		anchor := anchorByID[anchorID]
		for _, token := range anchor.RequiredTokens {
			tokens[token] = struct{}{}
		}
		if anchor.Marker != "" {
			tokens[anchor.Marker] = struct{}{}
		}
	}
	out := make([]string, 0, len(tokens))
	for token := range tokens {
		out = append(out, token)
	}
	sort.Strings(out)
	return out
}

func cloneTerms(in []Term) []Term {
	if in == nil {
		return nil
	}
	out := make([]Term, len(in))
	copy(out, in)
	for i := range out {
		out[i].Aliases = cloneStrings(out[i].Aliases)
	}
	return out
}

func cloneStrings(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func FindCandidate(set CandidateSet, id string) (Candidate, bool) {
	for _, candidate := range set.Candidates {
		if candidate.ID == id {
			return candidate, true
		}
	}
	return Candidate{}, false
}

func FindTerm(terms []Term, id string) (Term, bool) {
	for _, term := range terms {
		if term.ID == id {
			return term, true
		}
	}
	return Term{}, false
}
