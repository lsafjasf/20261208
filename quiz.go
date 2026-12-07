package coursetrans

// PublishedQuiz is a quiz already published to learners. Its answer is frozen
// at publish time so later source revisions never silently change it.
type PublishedQuiz struct {
	AnchorID      string `json:"anchor_id"`
	Version       string `json:"version"`
	Question      string `json:"question"`
	Answer        string `json:"answer"`
	SourceDeleted bool   `json:"source_deleted"`
}

// ReconcilePublished keeps published quizzes even when their source paragraph
// is removed; such quizzes simply keep the old versioned answer and are flagged
// with SourceDeleted.
func ReconcilePublished(published []PublishedQuiz, current CourseMaterial) []PublishedQuiz {
	live := make(map[string]bool, len(current.Paragraphs))
	for _, paragraph := range current.Paragraphs {
		live[paragraph.AnchorID] = true
	}

	reconciled := make([]PublishedQuiz, len(published))
	copy(reconciled, published)
	for i := range reconciled {
		reconciled[i].SourceDeleted = !live[reconciled[i].AnchorID]
	}
	return reconciled
}
