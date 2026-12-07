package peer

import (
	"testing"

	"peerreview/internal/domain"
)

func TestRevisionExpiresOnlyChangedOrRemovedAnchors(t *testing.T) {
	svc := newTestService(t)
	assignment := mustAssign(t, svc, "reviewer-lin")
	intro := mustReview(t, svc, assignment.ID, "p-intro", 5)
	analysis := mustReview(t, svc, assignment.ID, "p-analysis", 3)
	conclusion := mustReview(t, svc, assignment.ID, "p-conclusion", 4)

	if _, err := svc.AddReply(analysis.ID, "reviewer-lin", "", "仅讨论旧段落的数据口径。"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddFlag(FlagRequest{
		ReviewID: analysis.ID, ReviewerID: "reviewer-lin",
		Kind: "needs_citation", Note: "缺少高峰数据",
	}); err != nil {
		t.Fatal(err)
	}

	decisions, revision := mustRevisionV2(t, svc)
	if revision.Version != 2 || len(decisions) != 3 {
		t.Fatalf("unexpected revision decisions: v%d %d", revision.Version, len(decisions))
	}
	got := map[string]domain.ExpiryDecision{}
	for _, d := range decisions {
		got[d.AnchorID] = d
	}
	if got["p-intro"].Decision != "valid" || got["p-intro"].Reason != "anchor_unchanged" {
		t.Fatalf("unchanged anchor treated as stale: %+v", got["p-intro"])
	}
	if got["p-analysis"].Reason != "content_changed" {
		t.Fatalf("analysis reason=%s", got["p-analysis"].Reason)
	}
	if got["p-conclusion"].Reason != "paragraph_removed" {
		t.Fatalf("conclusion reason=%s", got["p-conclusion"].Reason)
	}

	valid := svc.State().Review(intro.ID)
	expiredAnalysis := svc.State().Review(analysis.ID)
	expiredConclusion := svc.State().Review(conclusion.ID)
	if valid.Status != domain.ReviewValid {
		t.Fatalf("intro should stay valid, got %s", valid.Status)
	}
	if expiredAnalysis.Status != domain.ReviewExpired || expiredConclusion.Status != domain.ReviewExpired {
		t.Fatalf("changed/removed reviews must expire: %s %s",
			expiredAnalysis.Status, expiredConclusion.Status)
	}
	if expiredAnalysis.Body == "" || len(expiredAnalysis.Replies) != 1 || len(expiredAnalysis.Flags) != 1 {
		t.Fatalf("expired review lost history: %+v", expiredAnalysis)
	}
	if len(svc.State().Reviews) != 3 {
		t.Fatalf("expired reviews were deleted, count=%d", len(svc.State().Reviews))
	}

	summary := svc.Scores("work-city-walk")
	if summary.CountedAssignments != 1 || summary.WorkScore != 5 {
		t.Fatalf("expired comments still affect score: %+v", summary)
	}
	records := scoreRecordsFor(svc.State(), assignment.ID)
	last := records[len(records)-1]
	if len(last.CountedReviewIDs) != 1 || len(last.ExpiredReviewIDs) != 2 || !last.Counted {
		t.Fatalf("score history does not separate expired reviews: %+v", last)
	}
}

func TestAllExpiredReviewsProduceZeroCountedScore(t *testing.T) {
	svc := newTestService(t)
	assignment := mustAssign(t, svc, "reviewer-bao")
	mustReview(t, svc, assignment.ID, "p-analysis", 3)
	_, _ = mustRevisionV2(t, svc)

	review := svc.State().Reviews[0]
	if review.Status != domain.ReviewExpired {
		t.Fatalf("review status=%s", review.Status)
	}
	summary := svc.Scores("work-city-walk")
	if summary.CountedAssignments != 0 || summary.WorkScore != 0 {
		t.Fatalf("all-expired work should not score: %+v", summary)
	}
	if len(summary.Assignments) != 1 || summary.Assignments[0].Counted ||
		summary.Assignments[0].Reason != "all_reviews_expired" {
		t.Fatalf("unexpected all-expired summary: %+v", summary.Assignments)
	}
}
