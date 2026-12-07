package mock

import "testing"

func TestDistractorsAreLocalAndDeterministic(t *testing.T) {
	first := Distractors(11, 4)
	second := Distractors(11, 4)
	if len(first) != 4 || len(second) != 4 {
		t.Fatalf("distractor counts = %d and %d", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("same seed produced different distractors: %v / %v", first, second)
		}
	}
}

func TestDemoContainsMockedVariantsAndHistory(t *testing.T) {
	demo := BuildDemo()
	if len(demo.Banks) != 2 || len(demo.Papers) != 3 {
		t.Fatalf("demo = %s", demo)
	}
	variants := 0
	for _, b := range demo.Banks {
		for _, q := range b.Questions {
			if q.Variant == nil {
				continue
			}
			variants++
			if q.Variant.AnswerDifference.Note == "" ||
				len(q.Variant.ApplicableCourses) == 0 ||
				len(q.Distractors) == 0 {
				t.Fatalf("incomplete mocked variant: %+v", q)
			}
		}
	}
	if variants != 2 {
		t.Fatalf("mocked variants = %d, want 2", variants)
	}
}
