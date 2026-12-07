package material

import (
	"testing"

	"reviewcards/internal/deck"
)

func TestExtractAndValidateMockV1(t *testing.T) {
	extraction := Extract(MockV1(), "v1")
	if extraction.MaterialVersion != "v1" {
		t.Fatalf("version = %q", extraction.MaterialVersion)
	}

	cards, rejected := deck.ValidateBatch(extraction.Candidates)

	// Two facts are deliberately incomplete: no answer (preempt-point) and
	// no phrasings (netpoll).
	if len(rejected) != 2 {
		t.Fatalf("rejected = %+v, want 2 incomplete facts", rejected)
	}
	missing := map[string]bool{}
	for _, rec := range rejected {
		for _, field := range rec.Missing {
			missing[field] = true
		}
	}
	if !missing["stem"] || !missing["answer"] {
		t.Fatalf("rejection reasons = %v, want both stem and answer", missing)
	}

	byConcept := map[string][]deck.Card{}
	for _, card := range cards {
		byConcept[card.Concept] = append(byConcept[card.Concept], card)
	}
	// 3 phrasings from the basics material + 2 from runtime-internals.
	if len(byConcept["go-scheduling"]) != 5 {
		t.Fatalf("go-scheduling candidates = %d, want one per phrasing", len(byConcept["go-scheduling"]))
	}
	if _, ok := byConcept["sysmon"]; !ok {
		t.Fatal("sysmon card should be complete and enter the queue")
	}
}

func TestExtractorEmitsDistinctPhrasings(t *testing.T) {
	extraction := Extract(MockV1(), "v1")
	stems := map[string]bool{}
	for _, candidate := range extraction.Candidates {
		if candidate.Stem != "" {
			stems[candidate.Stem] = true
		}
	}
	// One candidate per phrasing; the answer-less fact still contributes a
	// stem while the stem-less fact contributes none: 3+2+1+2+2 = 10.
	if len(stems) != 10 {
		t.Fatalf("distinct stems = %d, want multiple phrasings from the mock", len(stems))
	}
}

func TestBuildRefIndexTracksCourseEdits(t *testing.T) {
	v1 := BuildRefIndex(MockV1())
	if !v1.Has("mat-runtime-internals", "sec-scheduler") {
		t.Fatal("v1 index missing runtime-internals section")
	}

	v2 := BuildRefIndex(MockV2())
	if v2.Has("mat-runtime-internals", "sec-scheduler") {
		t.Fatal("removed material must disappear from v2 index")
	}
	if !v2.Has("mat-go-basics", "sec-channels") {
		t.Fatal("v2 index missing newly added channels section")
	}
}
