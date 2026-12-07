package coursetrans

import (
	"bufio"
	"embed"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed mockdata/*.tsv
var mockFS embed.FS

// MockMaterials loads the two embedded course-material revisions.
func MockMaterials() (v1 CourseMaterial, v2 CourseMaterial, err error) {
	v1, err = parseMockMaterial("mockdata/v1.tsv", "v1")
	if err != nil {
		return v1, v2, err
	}
	v2, err = parseMockMaterial("mockdata/v2.tsv", "v2")
	return v1, v2, err
}

func parseMockMaterial(name, version string) (CourseMaterial, error) {
	file, err := mockFS.Open(name)
	if err != nil {
		return CourseMaterial{}, err
	}
	defer file.Close()

	material := CourseMaterial{Version: version}
	scanner := bufio.NewScanner(file)
	line := 0
	for scanner.Scan() {
		line++
		row := strings.Split(scanner.Text(), "\t")
		if line == 1 || len(row) == 1 && row[0] == "" {
			continue
		}
		if len(row) != 3 {
			return CourseMaterial{}, fmt.Errorf("%s:%d: expected 3 columns, got %d", name, line, len(row))
		}
		kind, err := parseKind(row[1])
		if err != nil {
			return CourseMaterial{}, fmt.Errorf("%s:%d: %w", name, line, err)
		}
		material.Paragraphs = append(material.Paragraphs, Paragraph{
			AnchorID: row[0],
			Kind:     kind,
			Text:     row[2],
		})
	}
	return material, scanner.Err()
}

func parseKind(raw string) (Kind, error) {
	switch Kind(raw) {
	case KindLesson, KindExample, KindQuiz:
		return Kind(raw), nil
	default:
		return "", fmt.Errorf("unknown paragraph kind %q", raw)
	}
}

// MockSenseBook returns the polysemous dictionary used by the local mock.
func MockSenseBook() *SenseBook {
	return NewSenseBook(
		TermEntry{Term: "bank", Senses: []Sense{
			{Label: "finance", Zh: "银行"},
			{Label: "geography", Zh: "河岸"},
		}},
		TermEntry{Term: "spring", Senses: []Sense{
			{Label: "season", Zh: "春天"},
			{Label: "device", Zh: "弹簧"},
			{Label: "water", Zh: "泉水"},
		}},
		TermEntry{Term: "spring scale", Senses: []Sense{
			{Label: "physics", Zh: "弹簧秤"},
		}},
	)
}

// MockPublishedQuizzes are the quizzes published while v1 was live.
func MockPublishedQuizzes() []PublishedQuiz {
	return []PublishedQuiz{
		{AnchorID: "a3", Version: "v1", Question: "Choose the term meaning the edge of a river: riverbank or spring.", Answer: "riverbank"},
		{AnchorID: "a4", Version: "v1", Question: "What does a bank store for its customers?", Answer: "money"},
	}
}

// MockFiles lists embedded fixture file names, useful for diagnostics.
func MockFiles() ([]string, error) {
	return fs.Glob(mockFS, "mockdata/*.tsv")
}
