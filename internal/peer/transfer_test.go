package peer

import (
	"errors"
	"testing"

	"peerreview/internal/domain"
)

func TestTransferMustConfirmCurrentVersionAndRecordsAnchors(t *testing.T) {
	svc := newTestService(t)
	source := mustAssign(t, svc, "reviewer-bao")
	mustReview(t, svc, source.ID, "p-intro", 4)
	mustReview(t, svc, source.ID, "p-analysis", 5)
	mustReview(t, svc, source.ID, "p-conclusion", 4)
	mustRevisionV2(t, svc)

	if _, _, err := svc.Transfer(source.ID, "reviewer-wu", 1, nil); !errors.Is(err, ErrVersionMismatch) {
		t.Fatalf("stale version should be rejected, got %v", err)
	}
	if len(svc.State().Transfers) != 1 {
		t.Fatalf("rejected transfer should be kept for audit: %d", len(svc.State().Transfers))
	}
	rejected := svc.State().Transfers[0]
	if rejected.Status != "rejected" || rejected.ConfirmedVersion != 1 ||
		rejected.CurrentVersion != 2 || len(rejected.Anchors) != 3 {
		t.Fatalf("unexpected rejected transfer record: %+v", rejected)
	}

	transfer, target, err := svc.Transfer(source.ID, "reviewer-wu", 2, nil)
	if err != nil {
		t.Fatalf("transfer v2: %v", err)
	}
	if transfer.Status != "confirmed" || transfer.ConfirmedVersion != 2 ||
		transfer.CurrentVersion != 2 || len(transfer.Anchors) != 2 {
		t.Fatalf("transfer anchors not recorded: %+v", transfer)
	}
	if len(transfer.DroppedAnchorIDs) != 1 || transfer.DroppedAnchorIDs[0] != "p-conclusion" {
		t.Fatalf("removed anchor not marked dropped: %v", transfer.DroppedAnchorIDs)
	}
	if len(transfer.ReanchoredAnchorIDs) != 1 || transfer.ReanchoredAnchorIDs[0] != "p-analysis" {
		t.Fatalf("changed anchor not marked reanchored: %v", transfer.ReanchoredAnchorIDs)
	}
	if len(transfer.DetachedReviewIDs) != 3 {
		t.Fatalf("detached reviews not retained: %v", transfer.DetachedReviewIDs)
	}
	if svc.State().Assignment(source.ID).Status != domain.AssignmentTransferred {
		t.Fatal("source assignment should be transferred")
	}
	if target.Status != domain.AssignmentActive || target.WorkID != source.WorkID {
		t.Fatalf("unexpected target assignment: %+v", target)
	}
	for _, claim := range transfer.Anchors {
		if claim.Version != 2 {
			t.Fatalf("transferred anchor version=%d", claim.Version)
		}
	}

	oldSummary := svc.Scores("work-city-walk")
	if len(oldSummary.Assignments) != 1 || !oldSummary.Assignments[0].Counted ||
		oldSummary.Assignments[0].Score != 4 {
		t.Fatalf("valid comments on the transferred task should still score once: %+v", oldSummary)
	}

	mustReview(t, svc, target.ID, "p-intro", 4)
	summary := svc.Scores("work-city-walk")
	if summary.CountedAssignments != 2 || summary.WorkScore != 4 {
		t.Fatalf("unexpected post-transfer score: %+v", summary)
	}
	if len(summary.Assignments) != 2 {
		t.Fatalf("old and new assignments should both remain in history: %+v", summary.Assignments)
	}
}

func TestTransferToExistingReviewerMergesAssignment(t *testing.T) {
	svc := newTestService(t)
	source := mustAssign(t, svc, "reviewer-lin")
	target := mustAssign(t, svc, "reviewer-wu")
	if source.ID == target.ID {
		t.Fatal("expected distinct assignments")
	}
	_, targetAfter, err := svc.Transfer(source.ID, "reviewer-wu", 1, nil)
	if err != nil {
		t.Fatalf("transfer to existing reviewer: %v", err)
	}
	if targetAfter.ID != target.ID {
		t.Fatalf("transfer should reuse existing target assignment: %s != %s",
			targetAfter.ID, target.ID)
	}
	active := 0
	for _, a := range svc.State().Assignments {
		if a.ReviewerID == "reviewer-wu" && a.Status == domain.AssignmentActive {
			active++
		}
	}
	if active != 1 {
		t.Fatalf("transfer target was duplicated: %d active assignments", active)
	}
}

func TestReassignAfterTransferReusesHistoricalAssignment(t *testing.T) {
	svc := newTestService(t)
	source := mustAssign(t, svc, "reviewer-lin")
	if _, _, err := svc.Transfer(source.ID, "reviewer-wu", 1, nil); err != nil {
		t.Fatal(err)
	}
	again, merged, err := svc.Assign("work-city-walk", "reviewer-lin", 1)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != source.ID || !merged {
		t.Fatalf("reassignment created a duplicate task: %s != %s", again.ID, source.ID)
	}
	if again.Status != domain.AssignmentActive {
		t.Fatalf("reassigned task not reactivated: %s", again.Status)
	}
	if len(svc.State().Assignments) != 2 {
		t.Fatalf("expected source and transfer target only, got %d", len(svc.State().Assignments))
	}
}
