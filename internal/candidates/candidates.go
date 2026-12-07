package candidates

import (
	"fmt"
	"sort"
	"strings"

	"archiveentity/internal/model"
)

// Candidate is advisory only. It is generated from source/context/time
// observations and is never persisted as an entity relationship.
type Candidate struct {
	Key           string   `json:"key"`
	Hint          bool     `json:"hint"`
	Assessment    string   `json:"assessment"`
	Kind          string   `json:"kind"`
	EntityIDs     []string `json:"entityIds"`
	RecordIDs     []string `json:"recordIds"`
	SharedNames   []string `json:"sharedNames"`
	OriginalNames []string `json:"originalNames"`
	Signals       []Signal `json:"signals"`
	Reasons       []string `json:"reasons"`
	Traceable     bool     `json:"traceable"`
}

type Signal struct {
	Type      string `json:"type"`
	Detail    string `json:"detail"`
	Traceable bool   `json:"traceable"`
}

type Filter struct {
	Kind string
	Name string
}

type entityFacts struct {
	entity   model.Entity
	records  []model.Record
	names    map[string]string
	sources  map[string]bool
	contexts map[string]bool
	trace    bool
}

// Generate compares active entity nodes that share at least one normalized
// name. The output is deliberately pairwise so a chain of hints cannot imply
// a transitive merge.
func Generate(st *model.State, f Filter) []Candidate {
	wantName := model.NormalizeName(strings.TrimSpace(f.Name))
	var facts []entityFacts
	for _, e := range st.Entities {
		if e.Status != model.StatusActive {
			continue
		}
		if f.Kind != "" && e.Kind != f.Kind {
			continue
		}
		ef := entityFacts{
			entity:   e,
			names:    map[string]string{},
			sources:  map[string]bool{},
			contexts: map[string]bool{},
			trace:    true,
		}
		for _, rid := range e.RecordIDs {
			r, ok := st.RecordByID(rid)
			if !ok {
				ef.trace = false
				continue
			}
			ef.records = append(ef.records, r)
			ef.names[r.NormalizedName] = r.Name
			ef.sources[r.SourceID] = true
			ef.contexts[contextKey(r.Context)] = true
			src, ok := st.SourceByID(r.SourceID)
			if !ok || strings.TrimSpace(src.Citation) == "" {
				ef.trace = false
			}
		}
		if len(ef.records) == 0 {
			continue
		}
		if wantName != "" && !hasName(ef.names, wantName) {
			continue
		}
		facts = append(facts, ef)
	}

	var out []Candidate
	for i := 0; i < len(facts); i++ {
		for j := i + 1; j < len(facts); j++ {
			a, b := facts[i], facts[j]
			if a.entity.Kind != b.entity.Kind {
				continue
			}
			shared, original := sharedNames(a, b)
			if len(shared) == 0 {
				continue
			}
			if wantName != "" && !contains(shared, wantName) {
				continue
			}
			out = append(out, assess(a, b, shared, original))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SharedNames[0] != out[j].SharedNames[0] {
			return out[i].SharedNames[0] < out[j].SharedNames[0]
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func assess(a, b entityFacts, shared, original []string) Candidate {
	sourceOverlap, contextOverlap, timeOverlap, minGap, maxGap := compare(a, b)
	assessment := "name_only_hint"
	switch {
	case !a.trace || !b.trace:
		assessment = "untraceable_hint"
	case timeOverlap && sourceOverlap && contextOverlap:
		assessment = "strong_hint"
	case timeOverlap && (sourceOverlap || contextOverlap):
		assessment = "moderate_hint"
	case !timeOverlap && timeKnown(a, b) && maxGap <= 2 && (contextOverlap || sourceOverlap):
		assessment = "temporal_proximity_hint"
	case !timeOverlap && timeKnown(a, b) && contextOverlap && sourceOverlap:
		assessment = "temporal_gap_hint"
	case !timeOverlap && timeKnown(a, b):
		assessment = "likely_distinct"
	case !timeOverlap && !contextOverlap:
		assessment = "context_conflict"
	}

	c := Candidate{
		Key:           model.ShortHash([]string{a.entity.ID, b.entity.ID}),
		Hint:          true,
		Assessment:    assessment,
		Kind:          a.entity.Kind,
		EntityIDs:     []string{a.entity.ID, b.entity.ID},
		SharedNames:   shared,
		OriginalNames: original,
		Traceable:     a.trace && b.trace,
	}
	for _, r := range a.records {
		c.RecordIDs = append(c.RecordIDs, r.ID)
	}
	for _, r := range b.records {
		c.RecordIDs = append(c.RecordIDs, r.ID)
	}
	sort.Strings(c.RecordIDs)

	c.Signals = append(c.Signals, Signal{Type: "same_normalized_name", Detail: strings.Join(shared, ","), Traceable: true})
	c.Signals = append(c.Signals, Signal{Type: "same_kind", Detail: a.entity.Kind, Traceable: true})
	if sourceOverlap {
		c.Signals = append(c.Signals, Signal{Type: "same_source", Detail: overlapString(a.sources, b.sources), Traceable: true})
	}
	if contextOverlap {
		c.Signals = append(c.Signals, Signal{Type: "same_context", Detail: overlapString(a.contexts, b.contexts), Traceable: true})
	}
	if timeOverlap {
		c.Signals = append(c.Signals, Signal{Type: "time_overlap", Detail: fmt.Sprintf("%s <> %s", span(a), span(b)), Traceable: true})
	} else if timeKnown(a, b) {
		c.Signals = append(c.Signals, Signal{Type: "time_gap", Detail: fmt.Sprintf("%s / %s (gap %d-%d years)", span(a), span(b), minGap, maxGap), Traceable: true})
	}
	if !a.trace || !b.trace {
		c.Signals = append(c.Signals, Signal{Type: "citation_missing", Detail: "missing record/source citation", Traceable: false})
	}

	c.Reasons = append(c.Reasons, "同名规范化形式: "+strings.Join(shared, "、"))
	if sourceOverlap {
		c.Reasons = append(c.Reasons, "来源有交集: "+overlapString(a.sources, b.sources))
	} else {
		c.Reasons = append(c.Reasons, "来源不同")
	}
	if contextOverlap {
		c.Reasons = append(c.Reasons, "上下文一致: "+overlapString(a.contexts, b.contexts))
	} else {
		c.Reasons = append(c.Reasons, "上下文不同")
	}
	if timeOverlap {
		c.Reasons = append(c.Reasons, "时间重叠: "+span(a)+" / "+span(b))
	} else if timeKnown(a, b) {
		c.Reasons = append(c.Reasons, fmt.Sprintf("时间不重叠，相隔约 %d-%d 年", minGap, maxGap))
	} else {
		c.Reasons = append(c.Reasons, "时间信息不足")
	}
	c.Reasons = append(c.Reasons, "仅为候选提示；不会自动合并，需人工核对来源")
	return c
}

func compare(a, b entityFacts) (bool, bool, bool, int, int) {
	sourceOverlap := intersect(a.sources, b.sources)
	contextOverlap := intersect(a.contexts, b.contexts)
	timeOverlap := false
	minGap, maxGap := 0, 0
	gapInit := false
	for _, ra := range a.records {
		for _, rb := range b.records {
			if !ra.Time.Known() || !rb.Time.Known() {
				continue
			}
			if ra.Time.Overlaps(rb.Time) {
				timeOverlap = true
			}
			gap := ra.Time.GapYears(rb.Time)
			if !gapInit || gap < minGap {
				minGap = gap
			}
			if !gapInit || gap > maxGap {
				maxGap = gap
			}
			gapInit = true
		}
	}
	return sourceOverlap, contextOverlap, timeOverlap, minGap, maxGap
}

func sharedNames(a, b entityFacts) ([]string, []string) {
	var shared, original []string
	for norm, name := range a.names {
		if other, ok := b.names[norm]; ok {
			shared = append(shared, norm)
			original = append(original, name)
			if other != name {
				original = append(original, other)
			}
		}
	}
	sort.Strings(shared)
	sort.Strings(original)
	return shared, dedupe(original)
}

func intersect(a, b map[string]bool) bool {
	for k := range a {
		if b[k] {
			return true
		}
	}
	return false
}

func overlapString(a, b map[string]bool) string {
	var out []string
	for k := range a {
		if b[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func span(e entityFacts) string {
	var records []model.Record
	records = append(records, e.records...)
	t := model.AggregateSpan(records)
	if !t.Known() {
		return "时间不详"
	}
	return t.RangeLabel()
}

func timeKnown(a, b entityFacts) bool {
	return model.AggregateSpan(a.records).Known() && model.AggregateSpan(b.records).Known()
}

func contextKey(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(s)), " "))
}

func hasName(m map[string]string, key string) bool {
	_, ok := m[key]
	return ok
}

func contains(ss []string, v string) bool {
	for _, s := range ss {
		if s == v {
			return true
		}
	}
	return false
}

func dedupe(ss []string) []string {
	if len(ss) == 0 {
		return []string{}
	}
	out := []string{ss[0]}
	for _, s := range ss[1:] {
		if s != out[len(out)-1] {
			out = append(out, s)
		}
	}
	return out
}
