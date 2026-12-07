package bank

// Question is the active question-bank record. Historical exam-paper references
// point at Question.ID and are intentionally kept outside of this collection.
type Question struct {
	ID             string   `json:"id"`
	Stem           string   `json:"stem"`
	Answer         string   `json:"answer"`
	KnowledgePoint string   `json:"knowledgePoint"`
	Courses        []string `json:"courses,omitempty"`
	Options        []string `json:"options,omitempty"`
	Distractors    []string `json:"distractors,omitempty"`
	SourceIDs      []string `json:"sourceIds,omitempty"`
	Variant        *Variant `json:"variant,omitempty"`
}

// Variant keeps two related questions separate when their answer conventions or
// courses differ. The marker is also part of the merge identity so later merges
// cannot collapse it back into the reference question.
type Variant struct {
	GroupID           string           `json:"groupId"`
	ReferenceID       string           `json:"referenceId"`
	AnswerDifference  AnswerDifference `json:"answerDifference"`
	ApplicableCourses []string         `json:"applicableCourses"`
}

type AnswerDifference struct {
	Reference string `json:"reference"`
	Variant   string `json:"variant"`
	Note      string `json:"note,omitempty"`
}

type Bank struct {
	Name      string     `json:"name,omitempty"`
	Questions []Question `json:"questions"`
}

type ExamPaper struct {
	ID        string          `json:"id"`
	Title     string          `json:"title"`
	Course    string          `json:"course,omitempty"`
	Questions []ExamReference `json:"questions"`
}

// ExamReference is historical data. Deleting a question never removes it.
type ExamReference struct {
	QuestionID string  `json:"questionId"`
	Position   int     `json:"position"`
	Points     float64 `json:"points,omitempty"`
}

type PaperCheck struct {
	PaperID                  string   `json:"paperId"`
	PaperTitle               string   `json:"paperTitle"`
	Status                   string   `json:"status"`
	MissingQuestionIDs       []string `json:"missingQuestionIds,omitempty"`
	HistoricalReferenceCount int      `json:"historicalReferenceCount"`
}

type DeletionImpact struct {
	QuestionID       string       `json:"questionId"`
	RemovedFromBank  bool         `json:"removedFromBank"`
	QuestionSnapshot *Question    `json:"questionSnapshot,omitempty"`
	BankCountBefore  int          `json:"bankCountBefore"`
	BankCountAfter   int          `json:"bankCountAfter"`
	AffectedPaperIDs []string     `json:"affectedPaperIds,omitempty"`
	RecheckedPapers  []PaperCheck `json:"recheckedPapers"`
}

// OldExamReference records that history was preserved, not rewritten.
type OldExamReference struct {
	PaperID      string `json:"paperId"`
	PaperTitle   string `json:"paperTitle"`
	QuestionID   string `json:"questionId"`
	Position     int    `json:"position"`
	Preserved    bool   `json:"preserved"`
	QuestionGone bool   `json:"questionGone"`
}

type ClusterReport struct {
	ClusterID          string   `json:"clusterId"`
	QuestionIDs        []string `json:"questionIds"`
	VariantQuestionIDs []string `json:"variantQuestionIds,omitempty"`
}

type MergeReport struct {
	InputQuestions   int             `json:"inputQuestions"`
	OutputQuestions  int             `json:"outputQuestions"`
	DuplicatesMerged int             `json:"duplicatesMerged"`
	Clusters         []ClusterReport `json:"clusters"`
}

// Report is the persisted result. DeletionImpact and OldExamReferences are
// deliberately separate top-level JSON members.
type Report struct {
	QuestionBank      Bank               `json:"questionBank"`
	ExamPapers        []ExamPaper        `json:"examPapers,omitempty"`
	MergeReport       *MergeReport       `json:"mergeReport,omitempty"`
	DeletionImpact    *DeletionImpact    `json:"deletionImpact,omitempty"`
	OldExamReferences []OldExamReference `json:"oldExamReferences"`
}
