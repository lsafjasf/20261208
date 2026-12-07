package courseanchor

import (
	"strings"
	"testing"
)

func TestVerifierPassesAnchorsButNeverClaimsSemanticProof(t *testing.T) {
	_, set, report := testPackage(t)
	if !report.AllPassed {
		t.Fatal("expected all candidates to pass anchor checks")
	}
	for _, candidateReport := range report.Reports {
		if candidateReport.MachineSemanticStatus != SemanticStatus {
			t.Fatalf("semantic status = %q", candidateReport.MachineSemanticStatus)
		}
		if candidateReport.Fallback != FallbackReview {
			t.Fatalf("fallback = %q", candidateReport.Fallback)
		}
		if !candidateReport.GlossaryFingerprintMatch {
			t.Fatalf("%s glossary fingerprint was not verified", candidateReport.CandidateID)
		}
		for _, segmentCheck := range candidateReport.SegmentChecks {
			if !segmentCheck.Passed {
				t.Fatalf("%s/%s failed: %+v", candidateReport.CandidateID, segmentCheck.SourceSegmentID, segmentCheck)
			}
		}
	}
	if len(set.Candidates) != len(report.Reports) {
		t.Fatal("candidate/report count mismatch")
	}
}

func TestVerifierCatchesChangedNumberAndCitation(t *testing.T) {
	course, set, _ := testPackage(t)
	candidate := cloneCandidate(mustCandidate(t, set, "cand-standard"))
	original := candidate.Mappings[0].Text
	changed := strings.ReplaceAll(original, "2025", "2024")
	changed = strings.Replace(changed, "[1]", "[3]", 1)
	changed += " 版本 7。"
	candidate.Mappings[0].Text = changed

	report := VerifyCandidate(course, candidate, buildTime)
	if report.Passed {
		t.Fatal("changed facts should fail anchor verification")
	}
	segmentCheck := report.SegmentChecks[0]
	if !containsString(segmentCheck.MissingNumberTokens, "2025") {
		t.Fatalf("missing number tokens = %v", segmentCheck.MissingNumberTokens)
	}
	if !containsString(segmentCheck.UnexpectedNumberTokens, "2024") ||
		!containsString(segmentCheck.UnexpectedNumberTokens, "7") {
		t.Fatalf("unexpected number tokens = %v", segmentCheck.UnexpectedNumberTokens)
	}
	if !containsString(segmentCheck.MissingCitationMarkers, "[1]") {
		t.Fatalf("missing citations = %v", segmentCheck.MissingCitationMarkers)
	}
	if !containsString(segmentCheck.UnexpectedCitationMarkers, "[3]") {
		t.Fatalf("unexpected citations = %v", segmentCheck.UnexpectedCitationMarkers)
	}
}

func TestVerifierCatchesGlossaryDrift(t *testing.T) {
	course, set, _ := testPackage(t)
	candidate := cloneCandidate(mustCandidate(t, set, "cand-beginner"))
	candidate.Glossary[0].CanonicalDefinition += " 这个解释被改写了。"

	report := VerifyCandidate(course, candidate, buildTime)
	if report.Passed {
		t.Fatal("glossary drift should fail verification")
	}
	if report.GlossaryFingerprintMatch {
		t.Fatal("glossary fingerprint should not match")
	}
	var failedTerms int
	for _, segmentCheck := range report.SegmentChecks {
		for _, termCheck := range segmentCheck.TermChecks {
			if !termCheck.Passed {
				failedTerms++
			}
		}
	}
	if failedTerms == 0 {
		t.Fatal("expected a failed term check")
	}
}

func cloneCandidate(in Candidate) Candidate {
	out := in
	out.Glossary = cloneTerms(in.Glossary)
	out.Mappings = make([]Mapping, len(in.Mappings))
	copy(out.Mappings, in.Mappings)
	for i := range out.Mappings {
		out.Mappings[i].AnchorIDs = cloneStrings(out.Mappings[i].AnchorIDs)
		out.Mappings[i].TermIDs = cloneStrings(out.Mappings[i].TermIDs)
		out.Mappings[i].PreservedTokens = cloneStrings(out.Mappings[i].PreservedTokens)
		out.Mappings[i].Transformations = cloneStrings(out.Mappings[i].Transformations)
	}
	return out
}
