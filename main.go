package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"a11yquiz/internal/quiz"
)

type completabilityEntry struct {
	QuizID               string                    `json:"quizId"`
	Version              int                       `json:"version"`
	Legacy               bool                      `json:"legacy"`
	ConsistencyOK        bool                      `json:"consistencyOk"`
	MouseCompletable     bool                      `json:"mouseCompletable"`
	KeyboardCompletable  bool                      `json:"keyboardCompletable"`
	ScreenReaderComplete bool                      `json:"screenReaderAnnouncesEverything"`
	PublishAllowed       bool                      `json:"publishAllowed"`
	Simulations          []quiz.QuestionSimulation `json:"simulations"`
	Issues               []quiz.Issue              `json:"issues"`
}

func main() {
	mockDir := "mock"
	reportDir := "reports"
	if len(os.Args) > 2 {
		mockDir = os.Args[1]
		reportDir = os.Args[2]
	}
	if err := run(mockDir, reportDir); err != nil {
		fmt.Fprintln(os.Stderr, "validation failed:", err)
		os.Exit(2)
	}
}

func run(mockDir, reportDir string) error {
	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		return err
	}

	profile, err := loadProfile(filepath.Join(mockDir, "keyboard_steps.json"))
	if err != nil {
		return err
	}

	quizFiles := []string{
		"quiz_new_accessible.json",
		"quiz_new_blocked.json",
		"quiz_legacy_2025.json",
	}

	entries := make([]completabilityEntry, 0, len(quizFiles))
	legacySnapshots := make([]quiz.LegacySnapshot, 0)
	revisions := make([]quiz.RevisionReason, 0)
	blocked := false

	for _, name := range quizFiles {
		paper, err := loadQuiz(filepath.Join(mockDir, name))
		if err != nil {
			return err
		}
		report, simulations := quiz.Validate(paper, profile)
		allowed := quiz.PublishAllowed(report.Issues)
		if !allowed && !paper.Legacy {
			blocked = true
		}

		entries = append(entries, completabilityEntry{
			QuizID:               report.QuizID,
			Version:              report.Version,
			Legacy:               report.Legacy,
			ConsistencyOK:        report.ConsistencyOK,
			MouseCompletable:     report.MouseCompletable,
			KeyboardCompletable:  report.KeyboardCompletable,
			ScreenReaderComplete: report.ScreenReaderComplete,
			PublishAllowed:       allowed,
			Simulations:          simulations,
			Issues:               report.Issues,
		})

		if paper.Legacy {
			legacySnapshots = append(legacySnapshots, quiz.LegacySnapshot{
				QuizID:      paper.ID,
				Version:     paper.Version,
				RunSettings: paper.RunSettings,
				Preserved:   true,
			})
		}
		revisions = append(revisions, quiz.DeriveRevisionReasons(paper, report)...)
	}

	if err := writeJSON(filepath.Join(reportDir, "completability.json"), entries); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(reportDir, "legacy_run_configs.json"), legacySnapshots); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(reportDir, "revision_reasons.json"), revisions); err != nil {
		return err
	}

	for _, entry := range entries {
		status := "ALLOWED"
		if !entry.PublishAllowed {
			status = "BLOCKED"
		}
		fmt.Printf("%s\t%s\tmouse=%v keyboard=%v sr=%v\n",
			status, entry.QuizID, entry.MouseCompletable,
			entry.KeyboardCompletable, entry.ScreenReaderComplete)
	}

	if blocked {
		os.Exit(1)
	}
	return nil
}

func loadProfile(path string) (quiz.KeyboardProfile, error) {
	var profile quiz.KeyboardProfile
	if err := decodeJSON(path, &profile); err != nil {
		return profile, err
	}
	if len(profile.Steps) == 0 {
		return profile, fmt.Errorf("keyboard profile %s contains no steps", path)
	}
	return profile, nil
}

func loadQuiz(path string) (quiz.Quiz, error) {
	var paper quiz.Quiz
	if err := decodeJSON(path, &paper); err != nil {
		return paper, err
	}
	if paper.ID == "" || len(paper.Questions) == 0 {
		return paper, fmt.Errorf("quiz file %s is missing id or questions", path)
	}
	return paper, nil
}

func decodeJSON(path string, target any) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func writeJSON(path string, value any) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}
