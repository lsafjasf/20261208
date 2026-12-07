package mock

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"peerreview/internal/domain"
)

func TestMockCommentsAreDeterministicAndSimilar(t *testing.T) {
	at := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	revision := RevisionV2(at)
	first := CommentSet(revision)
	second := CommentSet(revision)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("mock comments are not deterministic:\n%v\n%v", first, second)
	}
	a := CommentFor("p-analysis", 0)
	b := CommentFor("p-analysis", 1)
	if a == b {
		t.Fatal("lookalike variants should still be distinct")
	}
	for _, phrase := range []string{"第 2 段", "换乘", "数据"} {
		if !strings.Contains(a, phrase) || !strings.Contains(b, phrase) {
			t.Fatalf("lookalike comments lost shared phrase %q:\n%s\n%s", phrase, a, b)
		}
	}
}

func TestInitialAndRevisionAnchorsHaveStableHashes(t *testing.T) {
	at := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	v1 := InitialWork(at)
	v2 := RevisionV2(at)
	if v1.CurrentVersion != 1 || v2.Version != 2 {
		t.Fatalf("unexpected versions: %d %d", v1.CurrentVersion, v2.Version)
	}
	var introV1, introV2 domain.Paragraph
	for _, p := range v1.Revisions[0].Paragraphs {
		if p.AnchorID == "p-intro" {
			introV1 = p
		}
	}
	for _, p := range v2.Paragraphs {
		if p.AnchorID == "p-intro" {
			introV2 = p
		}
	}
	if introV1.ContentHash == "" || introV1.ContentHash != introV2.ContentHash {
		t.Fatalf("unchanged anchor hash drift: %q %q", introV1.ContentHash, introV2.ContentHash)
	}
}
