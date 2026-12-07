package quiz

import "testing"

func sampleChoiceQuiz() Quiz {
	return Quiz{
		ID: "q", RunSettings: RunSettings{TimeLimitSeconds: 60, Hint: "h", Interaction: "keyboard-screen-reader"},
		Questions: []Question{
			{
				ID: "q1", Type: TypeSingleChoice, Stem: "s", Instruction: "i", Alternative: "a",
				Options: []Option{
					{ID: "a", Label: "A", Correct: true},
					{ID: "b", Label: "B", Correct: false},
				},
				Answer: []string{"a"},
			},
		},
	}
}

func TestConsistencyAcceptsWellFormedPaper(t *testing.T) {
	ok, issues := CheckConsistency(sampleChoiceQuiz())
	if !ok || len(issues) != 0 {
		t.Fatalf("expected no issues, got %v", issues)
	}
}

func TestConsistencyRejectsAnswerOutsideOptions(t *testing.T) {
	paper := sampleChoiceQuiz()
	paper.Questions[0].Answer = []string{"zzz"}
	ok, issues := CheckConsistency(paper)
	if ok {
		t.Fatal("expected consistency failure")
	}
	assertCode(t, issues, "CONSISTENCY_ANSWER_NOT_AN_OPTION")
}

func TestConsistencyRejectsCorrectFlagMismatch(t *testing.T) {
	paper := sampleChoiceQuiz()
	paper.Questions[0].Options[0].Correct = false
	_, issues := CheckConsistency(paper)
	assertCode(t, issues, "CONSISTENCY_CORRECT_FLAG_MISMATCH")
}

func TestConsistencyRejectsSingleChoiceWithoutOneCorrect(t *testing.T) {
	paper := sampleChoiceQuiz()
	paper.Questions[0].Options[0].Correct = false
	paper.Questions[0].Answer = nil
	_, issues := CheckConsistency(paper)
	assertCode(t, issues, "CONSISTENCY_SINGLE_CHOICE_CARDINALITY")
}

func TestConsistencyRejectsMultipleChoiceWithOneCorrect(t *testing.T) {
	paper := Quiz{
		ID: "m", RunSettings: RunSettings{TimeLimitSeconds: 60, Hint: "h"},
		Questions: []Question{{
			ID: "m1", Type: TypeMultiple, Stem: "s", Instruction: "i", Alternative: "a",
			Options: []Option{
				{ID: "a", Label: "A", Correct: true},
				{ID: "b", Label: "B", Correct: false},
			},
			Answer: []string{"a"},
		}},
	}
	_, issues := CheckConsistency(paper)
	assertCode(t, issues, "CONSISTENCY_MULTIPLE_CARDINALITY")
}

func assertCode(t *testing.T, issues []Issue, code string) {
	t.Helper()
	for _, issue := range issues {
		if issue.Code == code {
			return
		}
	}
	t.Fatalf("expected issue code %s, got %v", code, issues)
}
