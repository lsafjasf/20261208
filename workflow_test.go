package coursetrans

import (
	"strings"
	"testing"
)

func newTestWorkflow(t *testing.T) *Workflow {
	t.Helper()
	book := testBook()
	glossary := NewGlossary(book)
	if _, err := glossary.LockTerm("bank", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := glossary.LockTerm("spring scale", 0); err != nil {
		t.Fatal(err)
	}
	return NewWorkflow(glossary, book)
}

func TestWorkflowApplyRevisionFlagsMismatchAndRetainsAnswer(t *testing.T) {
	workflow := newTestWorkflow(t)
	v1, v2, err := MockMaterials()
	if err != nil {
		t.Fatal(err)
	}

	workflow.TranslateRevision(v1)
	workflow.PublishQuizzes()
	changes := workflow.ApplyRevision(v2)

	affected := map[string]bool{}
	for _, change := range changes {
		affected[change.AnchorID] = true
	}
	if affected["a3"] {
		t.Fatal("unchanged a3 must not be selected for re-translation")
	}

	deleted, ok := workflow.Table().Get("a4")
	if !ok {
		t.Fatal("deleted paragraph translation should still exist as an anchor")
	}
	if deleted.Status != StatusMismatched {
		t.Fatalf("deleted paragraph translation must be mismatched, got %s", deleted.Status)
	}

	added, ok := workflow.Table().Get("a5")
	if !ok || added.Status != StatusAffected || added.Version != "v2" {
		t.Fatalf("new paragraph should be an affected v2 segment: %+v", added)
	}

	var retained *PublishedQuiz
	for _, quiz := range workflow.Published() {
		if quiz.AnchorID == "a4" {
			quiz := quiz
			retained = &quiz
		}
	}
	if retained == nil {
		t.Fatal("published a4 quiz must be retained")
	}
	if !retained.SourceDeleted || retained.Version != "v1" || retained.Answer == "" {
		t.Fatalf("retained quiz lost its frozen answer: %+v", retained)
	}
}

func TestWorkflowProofreadKeepsLockedAnchorsStable(t *testing.T) {
	workflow := newTestWorkflow(t)
	v1, _, err := MockMaterials()
	if err != nil {
		t.Fatal(err)
	}
	workflow.TranslateRevision(v1)

	bankBefore, _ := workflow.Table().Get("a1")
	for round := 1; round <= 4; round++ {
		workflow.ProofreadRound(round)
	}
	bankAfter, _ := workflow.Table().Get("a1")
	if strings.Count(bankAfter.Translation, "银行") != strings.Count(bankBefore.Translation, "银行") {
		t.Fatalf("locked bank occurrences changed during batch proofreading:\n%s\n%s",
			bankBefore.Translation, bankAfter.Translation)
	}
	if strings.Contains(bankAfter.Translation, "河岸") {
		t.Fatalf("locked bank switched to another sense: %s", bankAfter.Translation)
	}
}

func TestExamplesAndQuizzesShareVersion(t *testing.T) {
	workflow := newTestWorkflow(t)
	v1, v2, err := MockMaterials()
	if err != nil {
		t.Fatal(err)
	}
	workflow.TranslateRevision(v1)
	workflow.ApplyRevision(v2)

	for _, paragraph := range v2.Paragraphs {
		seg, ok := workflow.Table().Get(paragraph.AnchorID)
		if !ok {
			t.Fatalf("missing segment for %s", paragraph.AnchorID)
		}
		if seg.Version != "v2" {
			t.Fatalf("%s (%s) must share material version v2, got %s",
				paragraph.AnchorID, paragraph.Kind, seg.Version)
		}
	}
}

func TestMockFixtureRoundTrip(t *testing.T) {
	v1, v2, err := MockMaterials()
	if err != nil {
		t.Fatal(err)
	}
	if v1.Version != "v1" || v2.Version != "v2" || len(v1.Paragraphs) != 4 || len(v2.Paragraphs) != 4 {
		t.Fatalf("unexpected mock materials: %+v %+v", v1, v2)
	}
	files, err := MockFiles()
	if err != nil || len(files) != 2 {
		t.Fatalf("embedded mock files missing: %v %v", files, err)
	}
}
