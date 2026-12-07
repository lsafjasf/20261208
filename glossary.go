package coursetrans

import (
	"encoding/json"
	"os"
	"slices"
	"strconv"
)

// Sense is one reading of a polysemous term.
type Sense struct {
	Label string `json:"label"`
	Zh    string `json:"zh"`
}

// TermEntry describes a term and every translation sense it can take.
type TermEntry struct {
	Term   string  `json:"term"`
	Senses []Sense `json:"senses"`
}

// SenseBook is the local mock of a polysemous bilingual dictionary.
type SenseBook struct {
	entries map[string][]Sense
}

func NewSenseBook(terms ...TermEntry) *SenseBook {
	book := &SenseBook{entries: make(map[string][]Sense)}
	for _, term := range terms {
		book.entries[term.Term] = term.Senses
	}
	return book
}

func (b *SenseBook) Senses(term string) ([]Sense, bool) {
	senses, ok := b.entries[term]
	return senses, ok
}

func (b *SenseBook) SenseAt(term string, idx int) (Sense, bool) {
	senses, ok := b.entries[term]
	if !ok || idx < 0 || idx >= len(senses) {
		return Sense{}, false
	}
	return senses[idx], true
}

// Anchor is the locked term anchor persisted as JSON.
type Anchor struct {
	Term        string `json:"term"`
	LockedZh    string `json:"locked_zh"`
	SenseLabel  string `json:"sense_label"`
	Locked      bool   `json:"locked"`
	Occurrences int    `json:"occurrences"`
}

// AnchorFile is the on-disk representation of term anchors.
type AnchorFile struct {
	Version string   `json:"version"`
	Anchors []Anchor `json:"anchors"`
}

// Glossary holds locked term anchors and the manual rollback history.
type Glossary struct {
	book    *SenseBook
	anchors map[string]*Anchor
	history []map[string]*Anchor
}

func NewGlossary(book *SenseBook) *Glossary {
	return &Glossary{book: book, anchors: make(map[string]*Anchor)}
}

// LockTerm pins one sense of a term. The previous lock set is pushed onto the
// rollback history before the new lock is applied, so a manual rollback can
// restore the previous group of locked translations.
func (g *Glossary) LockTerm(term string, senseIdx int) (Anchor, error) {
	sense, ok := g.book.SenseAt(term, senseIdx)
	if !ok {
		return Anchor{}, ErrUnknownSense{Term: term, Index: senseIdx}
	}
	g.history = append(g.history, cloneAnchors(g.anchors))
	g.anchors[term] = &Anchor{
		Term:       term,
		LockedZh:   sense.Zh,
		SenseLabel: sense.Label,
		Locked:     true,
	}
	return *g.anchors[term], nil
}

// RecordOccurrence counts how many paragraphs currently use the term.
func (g *Glossary) RecordOccurrence(term string, count int) {
	if anchor, ok := g.anchors[term]; ok {
		anchor.Occurrences = count
	}
}

// Lookup returns the locked translation for a term.
func (g *Glossary) Lookup(term string) (string, bool) {
	anchor, ok := g.anchors[term]
	if !ok || !anchor.Locked {
		return "", false
	}
	return anchor.LockedZh, true
}

func (g *Glossary) Anchor(term string) (Anchor, bool) {
	anchor, ok := g.anchors[term]
	if !ok {
		return Anchor{}, false
	}
	return *anchor, true
}

func (g *Glossary) LockedTerms() []string {
	terms := make([]string, 0, len(g.anchors))
	for term, anchor := range g.anchors {
		if anchor.Locked {
			terms = append(terms, term)
		}
	}
	slices.Sort(terms)
	return terms
}

// Rollback restores the previous group of locked translations.
func (g *Glossary) Rollback() (bool, error) {
	if len(g.history) == 0 {
		return false, nil
	}
	last := len(g.history) - 1
	// Clone on restore as well: the trimmed history keeps sharing the backing
	// array, so taking the snapshot directly would let later pushes mutate a
	// state that an earlier rollback is still using.
	g.anchors = cloneAnchors(g.history[last])
	g.history = g.history[:last:last]
	if last == 0 {
		g.history = nil
	}
	return true, nil
}

func (g *Glossary) HistoryDepth() int {
	return len(g.history)
}

func (g *Glossary) snapshot(version string) AnchorFile {
	anchors := make([]Anchor, 0, len(g.anchors))
	for _, term := range g.LockedTerms() {
		anchors = append(anchors, *g.anchors[term])
	}
	return AnchorFile{Version: version, Anchors: anchors}
}

// SaveAnchors writes term anchors to a JSON file.
func (g *Glossary) SaveAnchors(path, version string) error {
	return writeJSON(path, g.snapshot(version))
}

func cloneAnchors(src map[string]*Anchor) map[string]*Anchor {
	dst := make(map[string]*Anchor, len(src))
	for term, anchor := range src {
		copy := *anchor
		dst[term] = &copy
	}
	return dst
}

// ErrUnknownSense is returned when a lock references an unknown term/sense.
type ErrUnknownSense struct {
	Term  string
	Index int
}

func (e ErrUnknownSense) Error() string {
	return "unknown sense " + e.Term + " #" + strconv.Itoa(e.Index)
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
