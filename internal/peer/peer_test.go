package peer

import (
	"testing"
	"time"

	"peerreview/internal/domain"
	"peerreview/internal/mock"
	"peerreview/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	start := time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC)
	svc := New(store.New(t.TempDir()), testClock(start))
	if err := svc.Init(mock.InitialWork(start)); err != nil {
		t.Fatalf("init: %v", err)
	}
	return svc
}

func testClock(start time.Time) func() time.Time {
	current := start
	return func() time.Time {
		current = current.Add(time.Second)
		return current
	}
}

func mustAssign(t *testing.T, svc *Service, reviewer string) *domain.Assignment {
	t.Helper()
	assignment, _, err := svc.Assign(mock.WorkID, reviewer, 1)
	if err != nil {
		t.Fatalf("assign %s: %v", reviewer, err)
	}
	return assignment
}

func mustReview(t *testing.T, svc *Service, assignmentID, anchorID string, score int) *domain.Review {
	t.Helper()
	review, err := svc.SubmitReview(ReviewRequest{
		AssignmentID: assignmentID,
		AnchorID:     anchorID,
		Body:         mock.CommentFor(anchorID, score),
		Score:        score,
	})
	if err != nil {
		t.Fatalf("review %s/%s: %v", assignmentID, anchorID, err)
	}
	return review
}

func mustRevisionV2(t *testing.T, svc *Service) ([]domain.ExpiryDecision, *domain.WorkRevision) {
	t.Helper()
	revision := mock.RevisionV2(time.Date(2026, 12, 8, 2, 0, 0, 0, time.UTC))
	saved, decisions, err := svc.Revise(mock.WorkID, "v2", revision.Paragraphs)
	if err != nil {
		t.Fatalf("revise: %v", err)
	}
	return decisions, saved
}

func scoreRecordsFor(state *domain.State, assignmentID string) []domain.ScoreRecord {
	out := make([]domain.ScoreRecord, 0)
	for _, record := range state.ScoreHistory {
		if record.AssignmentID == assignmentID {
			out = append(out, record)
		}
	}
	return out
}
