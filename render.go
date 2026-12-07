package coursetrans

import (
	"fmt"
	"regexp"
	"slices"
)

// Resolver picks the Chinese rendering for one term occurrence.
type Resolver func(term string) (string, bool)

// lockedResolver always returns the glossary's locked translation.
func lockedResolver(glossary *Glossary) Resolver {
	return func(term string) (string, bool) {
		return glossary.Lookup(term)
	}
}

// proofResolver rotates unlocked polysemes by round while locked terms stay
// pinned to their anchor.
func proofResolver(glossary *Glossary, book *SenseBook, round int) Resolver {
	return func(term string) (string, bool) {
		if zh, ok := glossary.Lookup(term); ok {
			return zh, true
		}
		senses, ok := book.Senses(term)
		if !ok || len(senses) == 0 {
			return "", false
		}
		return senses[round%len(senses)].Zh, true
	}
}

// Render replaces every known term in text with the resolver's translation.
// Multi-word terms are applied first and matches are word-bounded so that, for
// example, "spring" never matches inside "spring scale".
func Render(text string, terms []string, resolve Resolver) string {
	ordered := append([]string(nil), terms...)
	slices.SortFunc(ordered, func(a, b string) int {
		return len(b) - len(a)
	})

	rendered := text
	for _, term := range ordered {
		zh, ok := resolve(term)
		if !ok {
			continue
		}
		pattern := fmt.Sprintf(`\b%s\b`, regexp.QuoteMeta(term))
		rendered = regexp.MustCompile(pattern).ReplaceAllString(rendered, zh)
	}
	return rendered
}

// Translate renders a paragraph's first-pass translation using locked anchors
// where available and the first dictionary sense otherwise.
func Translate(paragraph Paragraph, glossary *Glossary, book *SenseBook) string {
	resolve := func(term string) (string, bool) {
		if zh, ok := lockedResolver(glossary)(term); ok {
			return zh, true
		}
		if senses, ok := book.Senses(term); ok && len(senses) > 0 {
			return senses[0].Zh, true
		}
		return "", false
	}
	return Render(paragraph.Text, allTerms(book), resolve)
}

// Proofread runs one batch proofreading round. Locked term anchors are never
// altered; only unlocked polysemes may move to another sense.
func Proofread(
	paragraph Paragraph,
	glossary *Glossary,
	book *SenseBook,
	round int,
) string {
	return Render(paragraph.Text, allTerms(book), proofResolver(glossary, book, round))
}

// CountOccurrences reports how many word-bounded occurrences of term appear.
func CountOccurrences(text, term string) int {
	pattern := fmt.Sprintf(`\b%s\b`, regexp.QuoteMeta(term))
	return len(regexp.MustCompile(pattern).FindAllStringIndex(text, -1))
}

func allTerms(book *SenseBook) []string {
	terms := make([]string, 0, len(book.entries))
	for term := range book.entries {
		terms = append(terms, term)
	}
	return terms
}
