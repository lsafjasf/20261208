package deck

import "testing"

func TestValidateRejectsIncompleteCards(t *testing.T) {
	validSource := []Source{{MaterialID: "m1", Section: "s1"}}
	cases := []struct {
		name      string
		candidate Candidate
		want      []string
	}{
		{
			name:      "missing stem",
			candidate: Candidate{ID: "c1", Answer: "a", Sources: validSource},
			want:      []string{"stem"},
		},
		{
			name:      "missing answer",
			candidate: Candidate{ID: "c2", Stem: "q", Sources: validSource},
			want:      []string{"answer"},
		},
		{
			name:      "missing all sources",
			candidate: Candidate{ID: "c3", Stem: "q", Answer: "a"},
			want:      []string{"source"},
		},
		{
			name:      "blank source fields",
			candidate: Candidate{ID: "c4", Stem: "q", Answer: "a", Sources: []Source{{Section: "s1"}}},
			want:      []string{"source"},
		},
		{
			name:      "multiple missing",
			candidate: Candidate{ID: "c5", Sources: validSource},
			want:      []string{"stem", "answer"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, rec, ok := Validate(tc.candidate)
			if ok {
				t.Fatal("expected rejection, card entered the queue")
			}
			if !equalStrings(rec.Missing, tc.want) {
				t.Fatalf("missing = %v, want %v", rec.Missing, tc.want)
			}
		})
	}
}

func TestValidateAcceptsCompleteCard(t *testing.T) {
	card, _, ok := Validate(Candidate{
		ID:      "c1",
		Concept: "k1",
		Stem:    "  question  ",
		Answer:  " answer ",
		Sources: []Source{{MaterialID: "m1", Section: "s1"}},
	})
	if !ok {
		t.Fatal("complete card was rejected")
	}
	if card.Status != StatusActive {
		t.Fatalf("status = %q, want active", card.Status)
	}
	if card.Stem != "question" || card.Answer != "answer" {
		t.Fatalf("fields not trimmed: %+v", card)
	}
	if !card.Sources[0].Valid {
		t.Fatal("new card source should be marked valid")
	}
}

func TestValidateBatchPartitions(t *testing.T) {
	cards, rejected := ValidateBatch([]Candidate{
		{ID: "ok", Stem: "q", Answer: "a", Sources: []Source{{MaterialID: "m", Section: "s"}}},
		{ID: "bad", Stem: "q"},
	})
	if len(cards) != 1 || cards[0].ID != "ok" {
		t.Fatalf("accepted = %+v", cards)
	}
	if len(rejected) != 1 || rejected[0].CandidateID != "bad" {
		t.Fatalf("rejected = %+v", rejected)
	}
}

func equalStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
