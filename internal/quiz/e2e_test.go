package quiz

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func loadMock(t *testing.T, name string, target any) {
	t.Helper()
	path := filepath.Join("..", "..", "mock", name)
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}

func TestEndToEndMockPapers(t *testing.T) {
	var profile KeyboardProfile
	loadMock(t, "keyboard_steps.json", &profile)

	var accessible Quiz
	loadMock(t, "quiz_new_accessible.json", &accessible)
	report, simulations := Validate(accessible, profile)
	if !PublishAllowed(report.Issues) {
		t.Fatalf("accessible mock must publish, issues: %v", report.Issues)
	}
	for _, simulation := range simulations {
		if !simulation.AnswerReproduced || !simulation.ReachedSubmit {
			t.Fatalf("question %s not keyboard completable: %+v", simulation.QuestionID, simulation)
		}
	}

	var blocked Quiz
	loadMock(t, "quiz_new_blocked.json", &blocked)
	blockedReport, _ := Validate(blocked, profile)
	if PublishAllowed(blockedReport.Issues) {
		t.Fatal("blocked mock must not publish")
	}

	var legacy Quiz
	loadMock(t, "quiz_legacy_2025.json", &legacy)
	legacyReport, _ := Validate(legacy, profile)
	if !legacyReport.Legacy || !PublishAllowed(legacyReport.Issues) {
		t.Fatalf("legacy mock must keep original settings and stay publishable: %+v", legacyReport)
	}
	if legacy.RunSettings.Interaction != "mouse-click" ||
		legacy.RunSettings.TimeLimitSeconds != 900 {
		t.Fatalf("legacy run settings altered: %+v", legacy.RunSettings)
	}
}
