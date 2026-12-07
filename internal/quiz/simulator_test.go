package quiz

import "testing"

func testProfile() KeyboardProfile {
	return KeyboardProfile{
		Version: "test",
		Steps: []KeyStep{
			{ID: "stem", Action: "announce", MustAnnounce: "stem", AppliesTo: "all"},
			{ID: "instruction", Action: "announce", MustAnnounce: "instruction", AppliesTo: "all"},
			{ID: "alternative", Action: "announce", MustAnnounce: "alternative", AppliesTo: "all"},
			{ID: "time", Action: "announce", MustAnnounce: "timeLimit", AppliesTo: "all"},
			{ID: "hint", Action: "announce", MustAnnounce: "hint", AppliesTo: "all"},
			{ID: "alt", Action: "announce", MustAnnounce: "alt", AppliesTo: "image"},
			{ID: "to-options", Action: "focus_next", Key: "Tab", TargetRole: "option", AppliesTo: "choice"},
			{ID: "pick", Action: "select_correct_answer", Key: "Space", TargetRole: "option", PerAnswer: true, AppliesTo: "choice"},
			{ID: "to-field", Action: "focus_next", Key: "Tab", TargetRole: "textfield", AppliesTo: "fill"},
			{ID: "type", Action: "enter_text", Key: "Text", TargetRole: "textfield", AppliesTo: "fill"},
			{ID: "to-submit", Action: "focus_next", Key: "Tab", TargetRole: "submit", AppliesTo: "all"},
			{ID: "submit", Action: "submit", Key: "Enter", TargetRole: "submit", AppliesTo: "all"},
		},
	}
}

func TestKeyboardReproducesSameChoiceAnswer(t *testing.T) {
	paper := accessibleQuiz()
	results := RunSimulation(paper, testProfile())
	if len(results) != 1 {
		t.Fatalf("expected one simulation, got %d", len(results))
	}
	result := results[0]
	if result.Error != "" || !result.AnswerReproduced || !result.ReachedSubmit {
		t.Fatalf("keyboard path failed: %+v", result)
	}
	if len(result.SelectedAnswer) != 1 || result.SelectedAnswer[0] != "a" {
		t.Fatalf("wrong reproduced answer: %v", result.SelectedAnswer)
	}
	if len(result.MissingAnnouncements) != 0 {
		t.Fatalf("missing announcements: %v", result.MissingAnnouncements)
	}
}

func TestKeyboardReproducesMultipleAnswers(t *testing.T) {
	paper := Quiz{
		ID: "m", RunSettings: RunSettings{TimeLimitSeconds: 60, Hint: "h"},
		Questions: []Question{{
			ID: "m1", Type: TypeMultiple, Stem: "s", Instruction: "i", Alternative: "a",
			Options: []Option{
				{ID: "a", Label: "A", Correct: true},
				{ID: "b", Label: "B", Correct: true},
				{ID: "c", Label: "C", Correct: false},
			},
			Answer: []string{"a", "b"},
		}},
	}
	result := RunSimulation(paper, testProfile())[0]
	if !result.AnswerReproduced {
		t.Fatalf("expected both correct options selected, got %v (%s)", result.SelectedAnswer, result.Error)
	}
}

func TestKeyboardReproducesFillBlankAnswer(t *testing.T) {
	paper := Quiz{
		ID: "f", RunSettings: RunSettings{TimeLimitSeconds: 60, Hint: "h"},
		Questions: []Question{{
			ID: "f1", Type: TypeFillBlank, Stem: "s", Instruction: "i", Alternative: "a",
			Answer: []string{"Sprintf"},
		}},
	}
	result := RunSimulation(paper, testProfile())[0]
	if !result.AnswerReproduced || result.SelectedAnswer[0] != "Sprintf" {
		t.Fatalf("fill-blank answer not reproduced: %+v", result)
	}
}

func TestImageDescriptionIsAnnounced(t *testing.T) {
	paper := accessibleQuiz()
	paper.Questions[0].Type = TypeImage
	paper.Questions[0].ImageURL = "mock/img.png"
	paper.Questions[0].ImageAlt = "图片文字描述"
	result := RunSimulation(paper, testProfile())[0]
	if !result.AnswerReproduced {
		t.Fatalf("image question answer failed: %s", result.Error)
	}
	for _, missing := range result.MissingAnnouncements {
		if missing == "alt" {
			t.Fatal("image description must be announced")
		}
	}
}

func TestProfileWithMissingSubmitStepCannotComplete(t *testing.T) {
	profile := testProfile()
	steps := profile.Steps[:len(profile.Steps)-1]
	profile.Steps = steps
	result := RunSimulation(accessibleQuiz(), profile)[0]
	if result.ReachedSubmit {
		t.Fatal("quiz without submit step must not be completable")
	}
}
