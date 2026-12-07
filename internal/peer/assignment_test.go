package peer

import (
	"testing"

	"peerreview/internal/domain"
)

func TestDuplicateAssignmentMergesAndProducesOneScore(t *testing.T) {
	svc := newTestService(t)
	reviewer := "reviewer-lin"
	first, merged, err := svc.Assign("work-city-walk", reviewer, 1)
	if err != nil {
		t.Fatal(err)
	}
	if merged {
		t.Fatal("first assignment must not report a merge")
	}
	second, merged, err := svc.Assign("work-city-walk", reviewer, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !merged || first.ID != second.ID {
		t.Fatalf("duplicate assignment not merged: first=%s second=%s merged=%v",
			first.ID, second.ID, merged)
	}
	if len(svc.State().Assignments) != 1 {
		t.Fatalf("expected one assignment, got %d", len(svc.State().Assignments))
	}

	mustReview(t, svc, first.ID, "p-intro", 5)
	records := scoreRecordsFor(svc.State(), first.ID)
	if len(records) != 1 || !records[0].Counted || records[0].Score != 5 {
		t.Fatalf("expected one counted score, got %+v", records)
	}

	if _, merged, err := svc.Assign("work-city-walk", reviewer, 1); err != nil || !merged {
		t.Fatalf("second duplicate assign: merged=%v err=%v", merged, err)
	}
	if got := len(scoreRecordsFor(svc.State(), first.ID)); got != 1 {
		t.Fatalf("duplicate assignment added score records: %d", got)
	}

	// Re-submitting the same anchor updates one review and leaves one score.
	mustReview(t, svc, first.ID, "p-intro", 5)
	if got := len(scoreRecordsFor(svc.State(), first.ID)); got != 1 {
		t.Fatalf("idempotent review added score records: %d", got)
	}
	if got := len(svc.State().Reviews); got != 1 {
		t.Fatalf("expected one review, got %d", got)
	}
	summary := svc.Scores("work-city-walk")
	if summary.CountedAssignments != 1 || summary.WorkScore != 5 {
		t.Fatalf("duplicate assignment changed score summary: %+v", summary)
	}
	if svc.State().Assignments[0].Status != domain.AssignmentActive {
		t.Fatalf("assignment should remain active")
	}
}
