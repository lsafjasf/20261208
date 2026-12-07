package courseanchor

import (
	"reflect"
	"strings"
	"testing"
)

func TestCourseLockStableAndMutationDetected(t *testing.T) {
	course := NewCourse()
	if err := ValidateCourse(course); err != nil {
		t.Fatalf("validate course: %v", err)
	}
	if course.LockSHA256 == "" {
		t.Fatal("expected a computed lock")
	}
	again, err := LockHash(course)
	if err != nil {
		t.Fatalf("lock hash: %v", err)
	}
	if again != course.LockSHA256 {
		t.Fatalf("lock changed: %s != %s", again, course.LockSHA256)
	}

	mutated := course
	mutated.Segments = cloneSegments(course.Segments)
	mutated.Segments[0].Text += " 额外事实。"
	mutatedLock, err := LockHash(mutated)
	if err != nil {
		t.Fatalf("mutated lock: %v", err)
	}
	if mutatedLock == course.LockSHA256 {
		t.Fatal("text mutation did not change the lock")
	}
	if err := ValidateCourse(mutated); err == nil {
		t.Fatal("expected stale lock to be rejected")
	}
}

func TestCandidatesShareGlossaryAndPreserveAnchors(t *testing.T) {
	course, set, _ := testPackage(t)
	if len(set.Candidates) != 3 {
		t.Fatalf("expected three reading levels, got %d", len(set.Candidates))
	}
	if set.Generator != Generator {
		t.Fatalf("unexpected generator %q", set.Generator)
	}
	expectedGlossary, fingerprint, err := courseGlossary(course)
	if err != nil {
		t.Fatalf("glossary fingerprint: %v", err)
	}

	seenTexts := make(map[string]string)
	for _, candidate := range set.Candidates {
		if !reflect.DeepEqual(candidate.Glossary, expectedGlossary) {
			t.Fatalf("%s glossary differs across reading levels", candidate.ID)
		}
		if candidate.GlossaryFingerprint != fingerprint {
			t.Fatalf("%s glossary fingerprint mismatch", candidate.ID)
		}
		if len(candidate.Mappings) != len(course.Segments) {
			t.Fatalf("%s has %d mappings", candidate.ID, len(candidate.Mappings))
		}
		for _, mapping := range candidate.Mappings {
			segment := segmentByID(course, mapping.SourceSegmentID)
			if !reflect.DeepEqual(mapping.AnchorIDs, segment.AnchorIDs) {
				t.Fatalf("%s/%s anchor ids drifted", candidate.ID, segment.ID)
			}
			if !reflect.DeepEqual(mapping.TermIDs, segment.TermIDs) {
				t.Fatalf("%s/%s term ids drifted", candidate.ID, segment.ID)
			}
			if previous, exists := seenTexts[segment.ID]; exists && previous == mapping.Text {
				t.Fatalf("%s did not change reading difficulty for %s", candidate.ID, segment.ID)
			}
			seenTexts[segment.ID] = mapping.Text
			for _, anchorID := range segment.AnchorIDs {
				anchor := anchorByID(course, anchorID)
				for _, token := range anchor.RequiredTokens {
					if !strings.Contains(mapping.Text, token) {
						t.Fatalf("%s/%s lost token %q", candidate.ID, segment.ID, token)
					}
				}
				if anchor.Marker != "" && !strings.Contains(mapping.Text, anchor.Marker) {
					t.Fatalf("%s/%s lost citation %q", candidate.ID, segment.ID, anchor.Marker)
				}
			}
		}
	}

	first, err := BuildCandidates(course, buildTime)
	if err != nil {
		t.Fatalf("rebuild candidates: %v", err)
	}
	if !reflect.DeepEqual(first, set) {
		t.Fatal("candidate generation is not deterministic")
	}
}

func cloneSegments(in []Segment) []Segment {
	out := make([]Segment, len(in))
	copy(out, in)
	for i := range out {
		out[i].AnchorIDs = cloneStrings(out[i].AnchorIDs)
		out[i].TermIDs = cloneStrings(out[i].TermIDs)
	}
	return out
}

func segmentByID(course Course, id string) Segment {
	for _, segment := range course.Segments {
		if segment.ID == id {
			return segment
		}
	}
	return Segment{}
}

func anchorByID(course Course, id string) Anchor {
	for _, anchor := range course.Anchors {
		if anchor.ID == id {
			return anchor
		}
	}
	return Anchor{}
}
