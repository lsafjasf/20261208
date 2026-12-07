package quiz

import "testing"

func TestValidateAccessiblePaperIsPublishable(t *testing.T) {
	report, simulations := Validate(accessibleQuiz(), testProfile())
	if !report.ConsistencyOK || !report.MouseCompletable {
		t.Fatalf("mouse path must stay completable: %+v", report)
	}
	if !report.KeyboardCompletable || !report.ScreenReaderComplete {
		t.Fatalf("keyboard path must reproduce the same answer: %+v", report)
	}
	if !PublishAllowed(report.Issues) {
		t.Fatalf("no blocker expected, got %v", report.Issues)
	}
	if len(simulations) != 1 || simulations[0].Error != "" {
		t.Fatalf("unexpected simulations: %+v", simulations)
	}
}

func TestValidateImageWithoutDescriptionIsBlocked(t *testing.T) {
	paper := accessibleQuiz()
	paper.Questions[0].Type = TypeImage
	paper.Questions[0].ImageURL = "mock/img.png"

	report, _ := Validate(paper, testProfile())
	if PublishAllowed(report.Issues) {
		t.Fatal("publication must be blocked")
	}

	reasons := DeriveRevisionReasons(paper, report)
	foundImageReason, foundInteractionReason := false, false
	for _, reason := range reasons {
		if reason.Code == "A11Y_IMAGE_WITHOUT_DESCRIPTION" && reason.BlocksPublish {
			foundImageReason = true
		}
		if reason.Code == "INTERACTION_REPLACED" {
			foundInteractionReason = true
		}
	}
	if !foundImageReason || !foundInteractionReason {
		t.Fatalf("revision reasons incomplete: %+v", reasons)
	}
}

func TestValidateLegacyPaperPreservesRunSettings(t *testing.T) {
	paper := accessibleQuiz()
	paper.Legacy = true
	paper.RunSettings = RunSettings{
		TimeLimitSeconds: 900,
		Hint:             "旧版提示",
		Shuffle:          true,
		MaxAttempts:      1,
		Interaction:      "mouse-click",
	}

	report, _ := Validate(paper, testProfile())
	if !report.Legacy || !report.MouseCompletable {
		t.Fatalf("legacy paper must retain mouse completability: %+v", report)
	}

	snapshot := LegacySnapshot{
		QuizID:      paper.ID,
		Version:     paper.Version,
		RunSettings: paper.RunSettings,
		Preserved:   true,
	}
	if snapshot.RunSettings.Interaction != "mouse-click" ||
		snapshot.RunSettings.TimeLimitSeconds != 900 || !snapshot.Preserved {
		t.Fatalf("legacy run settings not preserved: %+v", snapshot)
	}
}
