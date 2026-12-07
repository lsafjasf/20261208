package quiz

import "testing"

func accessibleQuiz() Quiz {
	return Quiz{
		ID: "new", Version: 1, Legacy: false,
		RunSettings: RunSettings{TimeLimitSeconds: 300, Hint: "全局提示", Interaction: "keyboard-screen-reader"},
		Questions: []Question{
			{
				ID: "q1", Type: TypeSingleChoice,
				Stem: "题干", Instruction: "单选题说明", Alternative: "键盘替代交互说明",
				Options: []Option{
					{ID: "a", Label: "选项A", Correct: true},
					{ID: "b", Label: "选项B", Correct: false},
				},
				Answer: []string{"a"},
			},
		},
	}
}

func TestAccessiblePaperPasses(t *testing.T) {
	issues := CheckAccessibility(accessibleQuiz())
	if len(issues) != 0 {
		t.Fatalf("expected no accessibility issues, got %v", issues)
	}
}

func TestImageWithoutDescriptionBlocksPublication(t *testing.T) {
	paper := accessibleQuiz()
	paper.Questions[0].Type = TypeImage
	paper.Questions[0].ImageURL = "mock/img.png"
	issues := CheckAccessibility(paper)
	assertCode(t, issues, "A11Y_IMAGE_WITHOUT_DESCRIPTION")
	if PublishAllowed(issues) {
		t.Fatal("image question without description must block publication")
	}
}

func TestStemAloneIsNotEnough(t *testing.T) {
	paper := accessibleQuiz()
	paper.Questions[0].Instruction = ""
	paper.Questions[0].Alternative = ""
	issues := CheckAccessibility(paper)
	assertCode(t, issues, "A11Y_MISSING_INSTRUCTION")
	assertCode(t, issues, "A11Y_MISSING_ALTERNATIVE")
}

func TestUnreadableTimeLimitAndHintBlock(t *testing.T) {
	paper := accessibleQuiz()
	paper.RunSettings.TimeLimitSeconds = 0
	paper.RunSettings.Hint = ""
	issues := CheckAccessibility(paper)
	assertCode(t, issues, "A11Y_TIME_LIMIT_NOT_READABLE")
	assertCode(t, issues, "A11Y_HINT_NOT_READABLE")
}

func TestLegacyPaperKeepsOriginalSettingsAndIsExempt(t *testing.T) {
	paper := accessibleQuiz()
	paper.Legacy = true
	paper.Questions[0].Instruction = ""
	paper.Questions[0].Alternative = ""
	if issues := CheckAccessibility(paper); issues != nil {
		t.Fatalf("legacy papers must keep original run settings, got issues: %v", issues)
	}
}
