package coursetrans

import "slices"

// Workflow orchestrates translation, anchored diffing, batch proofreading and
// published-quiz reconciliation for one course-material track.
type Workflow struct {
	glossary  *Glossary
	book      *SenseBook
	anchors   *AnchorTable
	current   CourseMaterial
	published []PublishedQuiz
}

func NewWorkflow(glossary *Glossary, book *SenseBook) *Workflow {
	return &Workflow{
		glossary: glossary,
		book:     book,
		anchors:  NewAnchorTable(),
	}
}

// Current returns the material revision the workflow is built on.
func (w *Workflow) Current() CourseMaterial {
	return w.current
}

func (w *Workflow) Table() *AnchorTable {
	return w.anchors
}

func (w *Workflow) Published() []PublishedQuiz {
	return w.published
}

// TranslateRevision builds the anchored translation table for a revision.
func (w *Workflow) TranslateRevision(material CourseMaterial) {
	w.current = material
	for _, paragraph := range material.Paragraphs {
		w.anchors.Put(&Segment{
			AnchorID:    paragraph.AnchorID,
			Version:     material.Version,
			SourceHash:  SourceHash(paragraph.Text),
			Translation: Translate(paragraph, w.glossary, w.book),
			Status:      StatusSynced,
		})
	}
	w.refreshOccurrences(material)
}

// ApplyRevision diffs against the current revision and only re-translates the
// affected paragraphs. Removed paragraphs leave their translation flagged as
// mismatched; published quizzes keep their old answers.
func (w *Workflow) ApplyRevision(next CourseMaterial) []Change {
	changes := DiffRevisions(w.current, next)
	nextByID := make(map[string]Paragraph, len(next.Paragraphs))
	for _, paragraph := range next.Paragraphs {
		nextByID[paragraph.AnchorID] = paragraph
	}

	for _, change := range changes {
		switch change.Kind {
		case ChangeRemoved:
			w.anchors.MarkMismatched(change.AnchorID)
		case ChangeAdded, ChangeModified:
			paragraph := nextByID[change.AnchorID]
			w.anchors.Put(&Segment{
				AnchorID:    paragraph.AnchorID,
				Version:     next.Version,
				SourceHash:  SourceHash(paragraph.Text),
				Translation: Translate(paragraph, w.glossary, w.book),
				Status:      StatusAffected,
			})
		}
	}

	for _, paragraph := range next.Paragraphs {
		if !slices.ContainsFunc(changes, func(c Change) bool {
			return c.AnchorID == paragraph.AnchorID && c.Kind != ChangeRemoved
		}) {
			if seg, ok := w.anchors.Get(paragraph.AnchorID); ok && seg.Status != StatusMismatched {
				seg.Status = StatusSynced
				seg.Version = next.Version
			}
		}
	}

	w.current = next
	w.published = ReconcilePublished(w.published, next)
	w.refreshOccurrences(next)
	return changes
}

// PublishQuizzes snapshots the current quiz paragraphs as published material.
func (w *Workflow) PublishQuizzes() []PublishedQuiz {
	published := make([]PublishedQuiz, 0)
	for _, paragraph := range w.current.Paragraphs {
		if paragraph.Kind != KindQuiz {
			continue
		}
		seg, ok := w.anchors.Get(paragraph.AnchorID)
		answer := paragraph.Text
		if ok {
			answer = seg.Translation
		}
		published = append(published, PublishedQuiz{
			AnchorID: paragraph.AnchorID,
			Version:  w.current.Version,
			Question: paragraph.Text,
			Answer:   answer,
		})
	}
	w.published = published
	return published
}

// ProofreadRound reruns batch proofreading. Locked term anchors are preserved;
// unlocked polysemes rotate to the sense selected for this round.
func (w *Workflow) ProofreadRound(round int) {
	for _, paragraph := range w.current.Paragraphs {
		seg, ok := w.anchors.Get(paragraph.AnchorID)
		if !ok || seg.Status == StatusMismatched {
			continue
		}
		seg.Translation = Proofread(paragraph, w.glossary, w.book, round)
	}
}

func (w *Workflow) refreshOccurrences(material CourseMaterial) {
	counts := make(map[string]int)
	for _, term := range allTerms(w.book) {
		for _, paragraph := range material.Paragraphs {
			counts[term] += CountOccurrences(paragraph.Text, term)
		}
		w.glossary.RecordOccurrence(term, counts[term])
	}
}
