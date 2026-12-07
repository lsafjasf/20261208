package fieldmap

import (
	"sort"
	"strings"
)

// Candidate status values describe the review state of a generated match.
type CandidateStatus string

const (
	CandidatePending   CandidateStatus = "pending"
	CandidateConfirmed CandidateStatus = "confirmed"
	CandidateRejected  CandidateStatus = "rejected"
	CandidateSeparated CandidateStatus = "separated"
)

// Candidate kinds explain why two fields were suggested for review.
const (
	CandidateSemanticAlias = "semantic_alias"
	CandidateNameCollision = "same_name_cross_table"
	CandidateNameMatch     = "same_physical_name"
)

// Candidate is a machine-generated correspondence suggestion. It is never
// treated as an enabled mapping without an explicit human confirmation.
type Candidate struct {
	ID                   string          `json:"id"`
	Kind                 string          `json:"kind"`
	Source               Ref             `json:"source"`
	Target               Ref             `json:"target"`
	Signals              []string        `json:"signals"`
	Score                int             `json:"score"`
	SamePhysicalName     bool            `json:"samePhysicalName"`
	CrossTable           bool            `json:"crossTable"`
	DimensionMatch       bool            `json:"dimensionMatch"`
	DimensionDifferences []string        `json:"dimensionDifferences"`
	Recommended          bool            `json:"recommended"`
	Status               CandidateStatus `json:"status"`
}

// Matcher builds review candidates from a catalog and local lexicon.
type Matcher struct {
	catalog Catalog
	lexicon Lexicon
	fields  map[string]Field
}

// NewMatcher creates a matcher and indexes every qualified field.
func NewMatcher(catalog Catalog, lexicon Lexicon) *Matcher {
	m := &Matcher{catalog: catalog, lexicon: lexicon, fields: make(map[string]Field)}
	for _, schema := range catalog.Schemas {
		for _, field := range schema.Fields {
			field.Ref = Ref{Table: schema.Table, SchemaVersion: schema.Version, Name: field.Name}
			m.fields[field.Key()] = field
		}
	}
	return m
}

// Field returns a catalog field by its qualified reference.
func (m *Matcher) Field(ref Ref) (Field, bool) {
	field, ok := m.fields[ref.Key()]
	return field, ok
}

// Candidates returns deterministic candidate suggestions in ID order.
func (m *Matcher) Candidates() []Candidate {
	var fields []Field
	for _, schema := range m.catalog.Schemas {
		for _, field := range schema.Fields {
			field.Ref = Ref{Table: schema.Table, SchemaVersion: schema.Version, Name: field.Name}
			fields = append(fields, field)
		}
	}

	var candidates []Candidate
	for i := 0; i < len(fields); i++ {
		for j := i + 1; j < len(fields); j++ {
			if candidate, ok := m.buildCandidate(fields[i], fields[j]); ok {
				candidates = append(candidates, candidate)
			}
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].ID < candidates[j].ID })
	return candidates
}

func (m *Matcher) buildCandidate(source, target Field) (Candidate, bool) {
	var signals []string
	score := 0
	sourceName := NormalizeKey(source.Name)
	targetName := NormalizeKey(target.Name)
	sameName := sourceName != "" && sourceName == targetName
	crossTable := source.Table != target.Table

	if sameName {
		signals = append(signals, "physical_name_exact:"+source.Name)
		score += 30
	}

	matchedAliases := overlappingSemanticTokens(source, target)
	for _, token := range matchedAliases {
		signals = append(signals, "semantic_token_overlap:"+token)
		score += 15
	}

	signals, score = m.addAbbreviationSignals(source, target, signals, score)
	signals, score = m.addSynonymSignals(source, target, signals, score)
	if len(signals) == 0 {
		return Candidate{}, false
	}
	sort.Strings(signals)
	signals = uniqueSortedStrings(signals)

	dimensionDifferences := source.Dimensions.Differences(target.Dimensions)
	dimensionMatch := len(dimensionDifferences) == 0
	if dimensionMatch {
		score += 10
	}

	kind := CandidateSemanticAlias
	if crossTable && sameName {
		kind = CandidateNameCollision
	} else if sameName {
		kind = CandidateNameMatch
	}

	recommended := dimensionMatch && !(crossTable && sameName) && hasSemanticSignal(signals)
	return Candidate{
		ID:                   StableID("cand", source.Key(), target.Key()),
		Kind:                 kind,
		Source:               source.Ref,
		Target:               target.Ref,
		Signals:              signals,
		Score:                score,
		SamePhysicalName:     sameName,
		CrossTable:           crossTable,
		DimensionMatch:       dimensionMatch,
		DimensionDifferences: dimensionDifferences,
		Recommended:          recommended,
		Status:               CandidatePending,
	}, true
}

func (m *Matcher) addAbbreviationSignals(source, target Field, signals []string, score int) ([]string, int) {
	for abbreviation, expansion := range m.lexicon.Abbreviations {
		abbrKey := NormalizeKey(abbreviation)
		expansionKey := NormalizeKey(expansion)
		if abbrKey == "" || expansionKey == "" {
			continue
		}
		sourceTokens := fieldTokenSet(source)
		targetTokens := fieldTokenSet(target)
		// Try both orientations because the mock pair may be stored in either order.
		_, sourceHasAbbr := sourceTokens[abbrKey]
		_, targetHasExpansion := targetTokens[expansionKey]
		if sourceHasAbbr && targetHasExpansion {
			signals = append(signals, "abbreviation_expansion:"+abbreviation+"=>"+expansion)
			score += 25
		}
		_, targetHasAbbr := targetTokens[abbrKey]
		_, sourceHasExpansion := sourceTokens[expansionKey]
		if targetHasAbbr && sourceHasExpansion {
			signals = append(signals, "abbreviation_expansion:"+abbreviation+"=>"+expansion)
			score += 25
		}
	}
	return signals, score
}

func (m *Matcher) addSynonymSignals(source, target Field, signals []string, score int) ([]string, int) {
	sourceTokens := fieldTokenSet(source)
	targetTokens := fieldTokenSet(target)
	for canonical, group := range m.lexicon.Synonyms {
		keys := map[string]struct{}{NormalizeKey(canonical): {}}
		for _, value := range group {
			keys[NormalizeKey(value)] = struct{}{}
		}
		sourceHit := false
		targetHit := false
		for key := range keys {
			if key == "" {
				continue
			}
			if _, ok := sourceTokens[key]; ok {
				sourceHit = true
			}
			if _, ok := targetTokens[key]; ok {
				targetHit = true
			}
		}
		if sourceHit && targetHit {
			signals = append(signals, "lexicon_synonym:"+canonical)
			score += 20
		}
	}
	return signals, score
}

func fieldTokenSet(field Field) map[string]struct{} {
	values := make([]string, 0, len(field.Aliases)+2)
	values = append(values, field.Name, field.Label)
	values = append(values, field.Aliases...)
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		key := NormalizeKey(value)
		if key != "" {
			set[key] = struct{}{}
		}
	}
	return set
}

func overlappingSemanticTokens(source, target Field) []string {
	sourceTokens := semanticTokenSet(source)
	targetTokens := semanticTokenSet(target)
	var overlap []string
	for token := range sourceTokens {
		if _, ok := targetTokens[token]; ok {
			overlap = append(overlap, token)
		}
	}
	sort.Strings(overlap)
	return overlap
}

func semanticTokenSet(field Field) map[string]struct{} {
	values := append([]string{field.Label}, field.Aliases...)
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		key := NormalizeKey(value)
		if key != "" {
			set[key] = struct{}{}
		}
	}
	return set
}

func uniqueSortedStrings(values []string) []string {
	if len(values) == 0 {
		return values
	}
	result := values[:0]
	var previous string
	for i, value := range values {
		if i == 0 || value != previous {
			result = append(result, value)
		}
		previous = value
	}
	return result
}

func hasSemanticSignal(signals []string) bool {
	for _, signal := range signals {
		if strings.HasPrefix(signal, "semantic_token_overlap:") ||
			strings.HasPrefix(signal, "abbreviation_expansion:") ||
			strings.HasPrefix(signal, "lexicon_synonym:") {
			return true
		}
	}
	return false
}
