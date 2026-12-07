package coursetrans

import "testing"

func TestPublishedQuizKeepsOldAnswerAfterDeletion(t *testing.T) {
	published := []PublishedQuiz{
		{AnchorID: "a3", Version: "v1", Answer: "riverbank"},
		{AnchorID: "a4", Version: "v1", Answer: "money"},
	}
	current := CourseMaterial{Version: "v2", Paragraphs: []Paragraph{
		{AnchorID: "a3", Kind: KindQuiz, Text: "..."},
	}}

	reconciled := ReconcilePublished(published, current)
	byAnchor := map[string]PublishedQuiz{}
	for _, quiz := range reconciled {
		byAnchor[quiz.AnchorID] = quiz
	}

	if byAnchor["a3"].SourceDeleted {
		t.Fatal("a3 is still live and must not be flagged deleted")
	}
	deleted := byAnchor["a4"]
	if !deleted.SourceDeleted {
		t.Fatal("a4 source was removed and must be flagged")
	}
	if deleted.Answer != "money" || deleted.Version != "v1" {
		t.Fatalf("published answer must be preserved verbatim: %+v", deleted)
	}
}
