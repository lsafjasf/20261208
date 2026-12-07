package courseanchor

import (
	"testing"
)

func testPackage(t *testing.T) (Course, CandidateSet, AnchorReport) {
	t.Helper()
	course := NewCourse()
	if err := ValidateCourse(course); err != nil {
		t.Fatalf("validate course: %v", err)
	}
	set, err := BuildCandidates(course, buildTime)
	if err != nil {
		t.Fatalf("build candidates: %v", err)
	}
	report, err := VerifyCandidates(course, set, buildTime)
	if err != nil {
		t.Fatalf("verify candidates: %v", err)
	}
	if !report.AllPassed {
		t.Fatalf("expected all anchor checks to pass")
	}
	return course, set, report
}

func mustCandidate(t *testing.T, set CandidateSet, id string) Candidate {
	t.Helper()
	candidate, ok := FindCandidate(set, id)
	if !ok {
		t.Fatalf("missing candidate %q", id)
	}
	return candidate
}

func mustCandidateReport(t *testing.T, report AnchorReport, id string) CandidateReport {
	t.Helper()
	candidateReport, ok := CandidateReportFor(report.Reports, id)
	if !ok {
		t.Fatalf("missing report for %q", id)
	}
	return candidateReport
}
