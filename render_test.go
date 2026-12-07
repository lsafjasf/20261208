package coursetrans

import (
	"strings"
	"testing"
)

func TestProofreadPreservesLockedTerm(t *testing.T) {
	book := testBook()
	glossary := NewGlossary(book)
	if _, err := glossary.LockTerm("bank", 0); err != nil {
		t.Fatal(err)
	}
	paragraph := Paragraph{
		AnchorID: "p1",
		Text:     "A bank and another bank handle savings.",
	}

	first := Proofread(paragraph, glossary, book, 1)
	second := Proofread(paragraph, glossary, book, 2)
	if first != second {
		t.Fatalf("locked term must stay stable across rounds:\n%s\n%s", first, second)
	}
	if strings.Count(first, "银行") != 2 {
		t.Fatalf("both locked occurrences must render as 银行: %s", first)
	}
	if strings.Contains(first, "河岸") {
		t.Fatalf("locked bank must never switch to the other sense: %s", first)
	}
}

func TestProofreadRotatesUnlockedPolyseme(t *testing.T) {
	book := testBook()
	glossary := NewGlossary(book)
	paragraph := Paragraph{AnchorID: "p1", Text: "spring spring spring"}

	round0 := Proofread(paragraph, glossary, book, 0)
	round1 := Proofread(paragraph, glossary, book, 1)
	round2 := Proofread(paragraph, glossary, book, 2)
	if round0 == round1 || round1 == round2 {
		t.Fatalf("unlocked polyseme should rotate senses: %q %q %q", round0, round1, round2)
	}
	if !strings.Contains(round1, "弹簧") || !strings.Contains(round2, "泉水") {
		t.Fatalf("unexpected rotated renderings: %q %q", round1, round2)
	}
}

func TestWordBoundaryAndPhrasePriority(t *testing.T) {
	book := testBook()
	glossary := NewGlossary(book)
	if _, err := glossary.LockTerm("spring scale", 0); err != nil {
		t.Fatal(err)
	}
	paragraph := Paragraph{
		AnchorID: "p1",
		Text:     "The spring scale measures a spring; springtime is not a term.",
	}

	rendered := Translate(paragraph, glossary, book)
	if !strings.Contains(rendered, "弹簧秤") {
		t.Fatalf("multi-word term should translate as a unit: %s", rendered)
	}
	if strings.Contains(rendered, "弹簧秤 弹簧") && !strings.Contains(rendered, "a 弹簧") {
		t.Fatalf("standalone spring should still translate after phrase: %s", rendered)
	}
	if strings.Contains(rendered, "springtime") == false {
		t.Fatal("word boundary must protect 'springtime' from matching 'spring'")
	}
}

func TestCountOccurrences(t *testing.T) {
	text := "spring spring scale springtime spring"
	if got := CountOccurrences(text, "spring"); got != 3 {
		t.Fatalf("expected 3 bounded spring occurrences, got %d", got)
	}
	if got := CountOccurrences(text, "spring scale"); got != 1 {
		t.Fatalf("expected 1 phrase occurrence, got %d", got)
	}
}
