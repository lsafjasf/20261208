package decisionchain

import (
	"testing"
)

func TestValidateRejectsBrokenLinkAndMissingConfirmation(t *testing.T) {
	dataset := &Dataset{
		Meetings: []Meeting{{ID: "MTG-TEST"}},
		Candidates: []Candidate{{
			ID:         "CAND-TEST",
			MeetingID:  "MTG-TEST",
			Status:     "confirmed",
			DecisionID: "DEC-TEST",
		}},
		Decisions: []Decision{{
			ID:          "DEC-TEST",
			MeetingID:   "MTG-TEST",
			CandidateID: "CAND-TEST",
			Status:      "active",
		}},
		Links: []Link{{
			ID:       "LNK-BROKEN",
			Kind:     "decision_from_utterance",
			FromType: "decision",
			FromID:   "DEC-TEST",
			ToType:   "utterance",
			ToID:     "U-MISSING",
		}},
	}
	report := Validate(dataset, fixedReportTime)
	if report.OK {
		t.Fatal("invalid synthetic dataset should fail validation")
	}
	codes := map[string]bool{}
	for _, issue := range report.Issues {
		codes[issue.Code] = true
	}
	for _, code := range []string{"broken_link", "confirmation_missing", "approval_evidence_missing"} {
		if !codes[code] {
			t.Fatalf("expected issue code %s in %+v", code, report.Issues)
		}
	}
}

func TestRevocationPropagationClassifiesCompletedAndUnfinished(t *testing.T) {
	dataset := &Dataset{
		Decisions: []Decision{
			{ID: "DEC-ROOT", Status: "revoked", RevocationID: "REV-1", RevokedAt: "2026-12-08T09:00:00+08:00"},
			{ID: "DEC-CHILD", Status: "basis_lost"},
		},
		Actions: []Action{
			{ID: "ACT-DONE", Status: "done"},
			{ID: "ACT-RUN", Status: "in_progress"},
			{ID: "ACT-CHILD", Status: "todo"},
		},
		Links: []Link{
			{ID: "L-DEP", Kind: "decision_depends_decision", FromType: "decision", FromID: "DEC-CHILD", ToType: "decision", ToID: "DEC-ROOT"},
			{ID: "L-A1", Kind: "action_implements_decision", FromType: "action", FromID: "ACT-DONE", ToType: "decision", ToID: "DEC-ROOT"},
			{ID: "L-A2", Kind: "action_implements_decision", FromType: "action", FromID: "ACT-RUN", ToType: "decision", ToID: "DEC-ROOT"},
			{ID: "L-A3", Kind: "action_implements_decision", FromType: "action", FromID: "ACT-CHILD", ToType: "decision", ToID: "DEC-CHILD"},
		},
		Revocations: []Revocation{{
			ID: "REV-1", DecisionID: "DEC-ROOT", RevokedAt: "2026-12-08T09:00:00+08:00",
		}},
	}
	idx := BuildIndex(dataset)
	impact := AnalyzeRevocation(idx, dataset.Revocations[0])
	assertStringSet(t, impact.AffectedDecisionIDs, []string{"DEC-CHILD", "DEC-ROOT"})
	assertStringSet(t, impact.BasisLostDecisionIDs, []string{"DEC-CHILD"})
	assertStringSet(t, impact.StaleCompletedActionIDs, []string{"ACT-DONE"})
	assertStringSet(t, impact.StoppedActionIDs, []string{"ACT-RUN"})
	assertStringSet(t, impact.ReviewActionIDs, []string{"ACT-CHILD"})
}
