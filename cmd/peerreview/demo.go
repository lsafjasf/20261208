package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"peerreview/internal/domain"
	"peerreview/internal/mock"
	"peerreview/internal/peer"
	"peerreview/internal/store"
)

func runDemo(dataStore *store.Store) error {
	resetDemo(dataStore)
	demoFailures = 0
	start := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	svc := peer.New(dataStore, demoClock(start))
	if err := svc.Init(mock.InitialWork(start)); err != nil {
		return err
	}
	work := mock.WorkID
	reviewerA, reviewerB, reviewerC := mock.MustReviewer(0), mock.MustReviewer(1), mock.MustReviewer(2)
	fmt.Println("== v1 initial work ==")
	fmt.Printf("  work=%s version=v1 paragraphs=3\n", work)

	fmt.Println("\n== same reviewer receives the task twice ==")
	a1, _, err := svc.Assign(work, reviewerA, 1)
	if err != nil {
		return err
	}
	a2, merged2, err := svc.Assign(work, reviewerA, 1)
	if err != nil {
		return err
	}
	pass("duplicate assignment merged", merged2 && a1.ID == a2.ID && oneActive(svc.State(), reviewerA))
	fmt.Printf("  first=%s second=%s merged=%v activeAssignmentsForReviewer=%d\n",
		a1.ID, a2.ID, merged2, activeCount(svc.State(), reviewerA))

	b, _, err := svc.Assign(work, reviewerB, 1)
	if err != nil {
		return err
	}

	fmt.Println("\n== similar local mock reviews ==")
	fmt.Printf("  variant A: %s\n", mock.CommentFor("p-analysis", 0))
	fmt.Printf("  variant B: %s\n", mock.CommentFor("p-analysis", 1))
	reviewA1, err := svc.SubmitReview(peer.ReviewRequest{
		AssignmentID: a1.ID, AnchorID: "p-intro", Score: 5, Body: mock.CommentFor("p-intro", 0),
	})
	if err != nil {
		return err
	}
	reviewA2, err := svc.SubmitReview(peer.ReviewRequest{
		AssignmentID: a1.ID, AnchorID: "p-analysis", Score: 3, Body: mock.CommentFor("p-analysis", 0),
	})
	if err != nil {
		return err
	}
	reviewA3, err := svc.SubmitReview(peer.ReviewRequest{
		AssignmentID: a1.ID, AnchorID: "p-conclusion", Score: 4, Body: mock.CommentFor("p-conclusion", 0),
	})
	if err != nil {
		return err
	}
	_, err = svc.SubmitReview(peer.ReviewRequest{
		AssignmentID: b.ID, AnchorID: "p-intro", Score: 4, Body: mock.CommentFor("p-intro", 1),
	})
	if err != nil {
		return err
	}
	_, err = svc.SubmitReview(peer.ReviewRequest{
		AssignmentID: b.ID, AnchorID: "p-analysis", Score: 5, Body: mock.CommentFor("p-analysis", 1),
	})
	if err != nil {
		return err
	}
	_, err = svc.SubmitReview(peer.ReviewRequest{
		AssignmentID: b.ID, AnchorID: "p-conclusion", Score: 4, Body: mock.CommentFor("p-conclusion", 1),
	})
	if err != nil {
		return err
	}
	if _, err := svc.AddReply(reviewA1.ID, reviewerB, "", "开头确实清楚，我关注的是换乘点的遮阴问题。"); err != nil {
		return err
	}
	if _, err := svc.AddFlag(peer.FlagRequest{
		ReviewID: reviewA2.ID, ReviewerID: reviewerB, Kind: "needs_citation",
		Note: "需要高峰时段数据支撑",
	}); err != nil {
		return err
	}
	pass("reply and flag recorded", len(svc.State().Review(reviewA1.ID).Replies) == 1 &&
		len(svc.State().Review(reviewA2.ID).Flags) == 1)
	printScores(svc.Scores(work))

	fmt.Println("\n== revise work from v1 to v2 ==")
	revision := mock.RevisionV2(start.Add(time.Minute))
	_, decisions, err := svc.Revise(work, "补充数据并删除旧结论", revision.Paragraphs)
	if err != nil {
		return err
	}
	expired := 0
	for _, d := range decisions {
		if d.Decision == "expired" {
			expired++
		}
	}
	pass("only changed or removed paragraphs expire", expired == 4 && len(decisions) == 6)
	if svc.State().Review(reviewA1.ID).Status != domain.ReviewValid ||
		svc.State().Review(reviewA2.ID).Status != domain.ReviewExpired ||
		svc.State().Review(reviewA3.ID).Status != domain.ReviewExpired {
		return fmt.Errorf("unexpected review states after revision")
	}
	fmt.Printf("  rechecked=%d expired=%d retainedExpiredReviews=%d\n",
		len(decisions), expired, countExpired(svc.State()))
	printScores(svc.Scores(work))

	fmt.Println("\n== transfer requires current version ==")
	if _, _, err := svc.Transfer(b.ID, reviewerC, 1, nil); err != nil {
		if !errors.Is(err, peer.ErrVersionMismatch) {
			return err
		}
		fmt.Printf("  stale transfer rejected: %v\n", err)
	} else {
		return fmt.Errorf("stale transfer unexpectedly succeeded")
	}
	transfer, target, err := svc.Transfer(b.ID, reviewerC, 2, nil)
	if err != nil {
		return err
	}
	pass("transfer records confirmed version and anchors",
		transfer.ConfirmedVersion == 2 && len(transfer.Anchors) == 2 &&
			len(transfer.DroppedAnchorIDs) == 1 && len(transfer.ReanchoredAnchorIDs) == 1)
	fmt.Printf("  transfer=%s confirmed=v%d anchors=%d dropped=%v reanchored=%v targetAlias=%s\n",
		transfer.ID, transfer.ConfirmedVersion, len(transfer.Anchors),
		transfer.DroppedAnchorIDs, transfer.ReanchoredAnchorIDs, target.AnonymousAs)
	if _, err := svc.AddReply(reviewA2.ID, reviewerA, "", "该段已更新，此评论仅保留为历史。"); err != nil {
		return err
	}
	pass("expired review keeps replies and flags", len(svc.State().Review(reviewA2.ID).Replies) == 1 &&
		len(svc.State().Review(reviewA2.ID).Flags) == 1)

	if _, err := svc.SubmitReview(peer.ReviewRequest{
		AssignmentID: target.ID, AnchorID: "p-intro", Score: 4,
		Body: mock.CommentFor("p-intro", 1),
	}); err != nil {
		return err
	}
	summary := svc.Scores(work)
	pass("expired comments excluded and duplicate tasks not double scored",
		summary.CountedAssignments == 3 && summary.WorkScore == 4.33)
	printScores(summary)

	report, err := svc.Report(work)
	if err != nil {
		return err
	}
	if err := peer.WriteJSON(dataStore.Dir()+"/report.json", report); err != nil {
		return err
	}
	pass("expired comments retained in history", report.ExpiredRetained == 4)
	pass("anonymous report hides reviewer ids", reportIsAnonymous(report))
	fmt.Printf("\n== JSON evidence written to %s ==\n", dataStore.Dir())
	fmt.Printf("  state.json / transfer_anchors.json / expiry_decisions.json / score_history.json / identity_anchors.json / report.json\n")
	fmt.Printf("  countedAssignments=%d workScore=%.2f expiredRetained=%d\n",
		summary.CountedAssignments, summary.WorkScore, report.ExpiredRetained)
	if demoFailures > 0 {
		return fmt.Errorf("demo failed %d invariant checks", demoFailures)
	}
	return nil
}

func demoClock(start time.Time) func() time.Time {
	current := start
	return func() time.Time {
		current = current.Add(time.Second)
		return current
	}
}

func resetDemo(st *store.Store) {
	paths := []string{
		st.StatePath(), st.TransferAnchorsPath(), st.ExpiryDecisionsPath(),
		st.ScoreHistoryPath(), st.IdentityAnchorsPath(), st.Dir() + "/report.json",
	}
	for _, path := range paths {
		_ = os.Remove(path)
	}
}

func oneActive(state *domain.State, reviewerID string) bool {
	return activeCount(state, reviewerID) == 1
}

func activeCount(state *domain.State, reviewerID string) int {
	n := 0
	for _, assignment := range state.Assignments {
		if assignment.ReviewerID == reviewerID && assignment.Status == domain.AssignmentActive {
			n++
		}
	}
	return n
}

func countExpired(state *domain.State) int {
	n := 0
	for _, review := range state.Reviews {
		if review.Status == domain.ReviewExpired {
			n++
		}
	}
	return n
}

func reportIsAnonymous(report *peer.Report) bool {
	data, err := json.Marshal(report)
	if err != nil {
		return false
	}
	for _, reviewer := range mock.Reviewers() {
		if strings.Contains(string(data), reviewer) {
			return false
		}
	}
	return true
}

var demoFailures int

func pass(name string, ok bool) {
	status := "PASS"
	if !ok {
		status = "FAIL"
		demoFailures++
	}
	fmt.Printf("[%s] %s\n", status, name)
}

func printScores(summary peer.ScoreSummary) {
	fmt.Printf("  workScore=%.2f countedAssignments=%d\n", summary.WorkScore, summary.CountedAssignments)
	for _, item := range summary.Assignments {
		fmt.Printf("    %s %s score=%.2f counted=%v reason=%s reviews=%d expired=%d\n",
			item.AnonymousAs, item.Status, item.Score, item.Counted, item.Reason,
			len(item.CountedReviewIDs), len(item.ExpiredReviewIDs))
	}
}
