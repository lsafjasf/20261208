package deck

import (
	"testing"
	"time"
)

func sampleCard(id, concept, stem string, sources ...Source) Card {
	return Card{
		ID:      id,
		Concept: concept,
		Stem:    stem,
		Answer:  "same answer",
		Sources: sources,
		Status:  StatusActive,
	}
}

func TestMergeDuplicatesRetainsEverySource(t *testing.T) {
	first := sampleCard("c1", "k1", "q1", Source{MaterialID: "m1", Section: "s1", Valid: true})
	first.Progress = []Progress{{CardID: "c1", Attempts: []Attempt{{At: time.Unix(1, 0), Given: "a1", Correct: true}}}}

	second := sampleCard("c2", "k1", "q2", Source{MaterialID: "m2", Section: "s2", Valid: true})
	second.Progress = []Progress{{CardID: "c2", Attempts: []Attempt{{At: time.Unix(2, 0), Given: "a2", Correct: false}}}}

	third := sampleCard("c3", "k2", "q3", Source{MaterialID: "m3", Section: "s3", Valid: true})

	merged, records := MergeDuplicates([]Card{first, second, third})
	if len(merged) != 2 {
		t.Fatalf("merged card count = %d, want 2", len(merged))
	}

	kept := merged[0]
	if kept.ID != "c1" {
		t.Fatalf("kept id = %q, want first card c1", kept.ID)
	}
	if len(kept.Sources) != 2 {
		t.Fatalf("sources = %+v, want both retained", kept.Sources)
	}
	if len(kept.MergeOf) != 1 || kept.MergeOf[0] != "c2" {
		t.Fatalf("mergeOf = %v", kept.MergeOf)
	}
	if len(kept.AltStems) != 1 || kept.AltStems[0] != "q2" {
		t.Fatalf("alt stems = %v", kept.AltStems)
	}

	if len(kept.Progress) != 2 || kept.Progress[1].CardID != "c2" {
		t.Fatalf("student answers not preserved: %+v", kept.Progress)
	}
	if kept.Progress[0].Attempts[0].Given != "a1" || kept.Progress[1].Attempts[0].Given != "a2" {
		t.Fatal("existing answers were altered during merge")
	}

	if len(records) != 1 || records[0].KeptID != "c1" || len(records[0].MergedIDs) != 1 {
		t.Fatalf("merge record = %+v", records)
	}
	if len(records[0].Sources) != 2 {
		t.Fatalf("record sources = %+v", records[0].Sources)
	}
}

func TestMergeDuplicatesDeduplicatesSharedSources(t *testing.T) {
	shared := Source{MaterialID: "m1", Section: "s1", Valid: true}
	first := sampleCard("c1", "k1", "q1", shared)
	second := sampleCard("c2", "k1", "q2", shared, Source{MaterialID: "m1", Section: "s2", Valid: true})

	merged, _ := MergeDuplicates([]Card{first, second})
	if len(merged[0].Sources) != 2 {
		t.Fatalf("sources = %+v, want shared source deduplicated", merged[0].Sources)
	}
}

func TestMergeDuplicatesLeavesUniqueCardsAlone(t *testing.T) {
	card := sampleCard("c1", "k1", "q1", Source{MaterialID: "m1", Section: "s1"})
	merged, records := MergeDuplicates([]Card{card})
	if len(merged) != 1 || len(records) != 0 || len(merged[0].MergeOf) != 0 {
		t.Fatalf("unique card changed unexpectedly: %+v %+v", merged, records)
	}
}
