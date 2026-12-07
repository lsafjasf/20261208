package grader

import (
	"strings"
	"testing"
)

func TestPreflightRejectsDimensionOverlapAndEvidenceGap(t *testing.T) {
	scenario := BuildMockScenario()
	rubric := scenario.CurrentVersion.Rubric
	rubric.Dimensions = append([]Dimension(nil), rubric.Dimensions...)
	for i := range rubric.Dimensions {
		if rubric.Dimensions[i].ID == "reasoning" {
			rubric.Dimensions[i].EvidenceKeys = []string{"thesis"}
		}
	}

	answer := mockAnswer("GAP-1", "S-GAP", ScopeClass, mockProfiles[0])
	var retained []Evidence
	for _, evidence := range answer.Evidence {
		if evidence.DimensionID != "reasoning" {
			retained = append(retained, evidence)
		}
	}
	answer.Evidence = retained

	report := Preflight(rubric, []Answer{answer}, nil)
	if report.OK {
		t.Fatal("preflight unexpectedly passed")
	}
	if !checkFailed(report, "dimension_overlap") {
		t.Fatal("dimension overlap was not rejected")
	}
	if !checkFailed(report, "answer_evidence_gaps") {
		t.Fatal("evidence gap was not rejected")
	}
	if !issueContains(report.Issues, "dimension_overlap") {
		t.Fatal("overlap issue missing from report")
	}
	if !issueContains(report.Issues, "evidence_gap") {
		t.Fatal("evidence gap issue missing from report")
	}
}

func TestHiddenGateBlocksClassReevaluation(t *testing.T) {
	scenario := BuildMockScenario()
	proposed := scenario.ProposedVersion
	proposed.HiddenSamples = append([]HiddenSample(nil), proposed.HiddenSamples...)
	proposed.HiddenSamples[0].ExpectedMax = 10
	proposed.HiddenSamples[0].ExpectedMin = 0

	answers := append(append([]Answer{}, scenario.ClassAnswers...), hiddenAnswers(proposed)...)
	preflight := Preflight(proposed.Rubric, answers, proposed.TeacherAdjustments)
	gate := EvaluateHiddenSamples(proposed, preflight)
	if gate.Consistent {
		t.Fatal("inconsistent hidden sample did not block the gate")
	}
	if gate.Decision != "block_class_reevaluation" {
		t.Fatalf("unexpected gate decision %q", gate.Decision)
	}

	next, report := ReevaluateAffected(
		scenario.CurrentVersion,
		proposed,
		scenario.ClassAnswers,
		scenario.InitialResults,
		gate,
	)
	if report.GatePassed {
		t.Fatal("class report passed a blocked hidden gate")
	}
	if report.Decision != "skipped_hidden_gate_blocked" {
		t.Fatalf("unexpected class decision %q", report.Decision)
	}
	for answerID, before := range scenario.InitialResults {
		if next[answerID].AutoScore != before.AutoScore ||
			next[answerID].FinalScore != before.FinalScore {
			t.Fatalf("result %s was changed despite blocked gate", answerID)
		}
	}
}

func TestOnlyAffectedAnswersUpdateAndLocksArePreserved(t *testing.T) {
	scenario := BuildMockScenario()
	answers := append(append([]Answer{}, scenario.ClassAnswers...), hiddenAnswers(scenario.ProposedVersion)...)
	preflight := Preflight(
		scenario.ProposedVersion.Rubric,
		answers,
		scenario.ProposedVersion.TeacherAdjustments,
	)
	gate := EvaluateHiddenSamples(scenario.ProposedVersion, preflight)
	if !gate.Consistent || !gate.PreflightOK {
		t.Fatalf("expected hidden gate to pass: %v", gate.BlockingReasons)
	}

	working := ApplyTeacherAdjustments(
		cloneResults(scenario.InitialResults),
		scenario.ProposedVersion.TeacherAdjustments,
	)
	next, report := ReevaluateAffected(
		scenario.CurrentVersion,
		scenario.ProposedVersion,
		scenario.ClassAnswers,
		working,
		gate,
	)
	if !report.GatePassed {
		t.Fatal("gate should have passed")
	}
	if len(report.Diff.ChangedDimensions) != 1 || report.Diff.ChangedDimensions[0] != "extension" {
		t.Fatalf("unexpected rubric diff: %+v", report.Diff)
	}
	if !equalStrings(report.AffectedIDs, []string{"A01", "A02", "A04", "A06", "A07"}) {
		t.Fatalf("unexpected affected answers: %v", report.AffectedIDs)
	}
	if !equalStrings(report.UnaffectedIDs, []string{"A03", "A05", "A08"}) {
		t.Fatalf("unexpected unaffected answers: %v", report.UnaffectedIDs)
	}
	if len(report.Updated) != 3 {
		t.Fatalf("expected 3 automatic updates, got %+v", report.Updated)
	}

	if next["A02"].Manual == nil || next["A02"].FinalScore != 84 {
		t.Fatal("manual grade A02 was overwritten")
	}
	if next["A06"].FinalScore != scenario.InitialResults["A06"].FinalScore {
		t.Fatal("confirmed grade A06 was overwritten")
	}
	if next["A06"].RubricVersionID != "v1" {
		t.Fatal("confirmed result version changed")
	}
	if next["A03"].FinalScore != scenario.InitialResults["A03"].FinalScore {
		t.Fatal("unaffected confirmed grade A03 changed")
	}
}

func checkFailed(report PreflightReport, name string) bool {
	for _, check := range report.Checks {
		if check.Name == name {
			return !check.Passed
		}
	}
	return false
}

func issueContains(issues []Issue, code string) bool {
	for _, issue := range issues {
		if strings.Contains(issue.Code, code) {
			return true
		}
	}
	return false
}

func equalStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
