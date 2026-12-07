package peer

import (
	"fmt"
	"strconv"
	"strings"

	"peerreview/internal/anchor"
	"peerreview/internal/domain"
)

type ReviewRequest struct {
	AssignmentID string
	AnchorID     string
	Body         string
	Score        int
}

func (s *Service) SubmitReview(req ReviewRequest) (*domain.Review, error) {
	assignment := s.state.Assignment(req.AssignmentID)
	if assignment == nil {
		return nil, ErrAssignmentNotFound
	}
	if assignment.Status != domain.AssignmentActive {
		return nil, ErrAssignmentClosed
	}
	req.AnchorID = strings.TrimSpace(req.AnchorID)
	req.Body = strings.TrimSpace(req.Body)
	if req.Body == "" {
		return nil, ErrEmptyReview
	}
	if req.Score < 1 || req.Score > 5 {
		return nil, ErrInvalidScore
	}
	claim, ok := assignmentAnchor(assignment, req.AnchorID)
	if !ok {
		return nil, ErrAnchorMissing
	}
	if stale(assignment, req.AnchorID) {
		return nil, fmt.Errorf("%w: %s", ErrAnchorChanged, req.AnchorID)
	}
	_, rev, err := s.work(assignment.WorkID)
	if err != nil {
		return nil, err
	}
	snapshot, ok := anchor.ReviewSnapshot(rev, req.AnchorID)
	if !ok {
		return nil, ErrAnchorMissing
	}
	if snapshot.ContentHash != claim.ContentHash {
		return nil, fmt.Errorf("%w: %s", ErrAnchorChanged, req.AnchorID)
	}

	reviewID := shortID("R", assignment.ID, req.AnchorID)
	if existing := s.findReview(reviewID); existing != nil {
		if existing.Status == domain.ReviewExpired {
			return nil, fmt.Errorf("review %s is expired; the reviewer needs a fresh assignment", existing.ID)
		}
		existing.Body = req.Body
		existing.Score = req.Score
		existing.Revision++
		existing.UpdatedAt = s.clock()
		s.record("review_updated", existing.ID)
		if err := s.refreshScores("review_updated"); err != nil {
			return nil, err
		}
		if err := s.Save(); err != nil {
			return nil, err
		}
		return existing, nil
	}

	at := s.clock()
	review := domain.Review{
		ID:                 reviewID,
		AssignmentID:       assignment.ID,
		WorkID:             assignment.WorkID,
		ReviewerID:         assignment.ReviewerID,
		LinkID:             assignment.LinkID,
		AnonymousAs:        assignment.AnonymousAs,
		Anchor:             snapshot,
		Body:               req.Body,
		Score:              req.Score,
		Status:             domain.ReviewValid,
		Revision:           1,
		CreatedAt:          at,
		UpdatedAt:          at,
		LastCheckedVersion: assignment.CurrentVersion,
	}
	s.state.Reviews = append(s.state.Reviews, review)
	s.record("review_submitted", review.ID+"@"+req.AnchorID)
	if err := s.refreshScores("review_submitted"); err != nil {
		return nil, err
	}
	if err := s.Save(); err != nil {
		return nil, err
	}
	return &s.state.Reviews[len(s.state.Reviews)-1], nil
}

func (s *Service) findReview(id string) *domain.Review {
	return s.state.Review(id)
}

func assignmentAnchor(assignment *domain.Assignment, anchorID string) (domain.AnchorSnapshot, bool) {
	for _, claim := range assignment.Anchors {
		if claim.AnchorID == anchorID {
			return claim, true
		}
	}
	return domain.AnchorSnapshot{}, false
}

func stale(assignment *domain.Assignment, anchorID string) bool {
	for _, id := range assignment.StaleAnchorIDs {
		if id == anchorID {
			return true
		}
	}
	return false
}

func (s *Service) AddReply(reviewID, reviewerID, parentID, body string) (*domain.Reply, error) {
	review := s.state.Review(reviewID)
	if review == nil {
		return nil, ErrReviewNotFound
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, ErrEmptyReview
	}
	round := s.roundForAssignment(review.AssignmentID)
	link := s.state.Link(review.WorkID, round, reviewerID)
	if link == nil {
		return nil, ErrNoLink
	}
	if parentID != "" {
		found := false
		for _, reply := range review.Replies {
			if reply.ID == parentID {
				found = true
				break
			}
		}
		if !found {
			return nil, ErrReplyParent
		}
	}
	reply := domain.Reply{
		ID:          shortID("RP", review.ID, reviewerID, strconv.Itoa(len(review.Replies)+1)),
		ReviewID:    review.ID,
		ParentID:    parentID,
		ReviewerID:  reviewerID,
		AnonymousAs: link.AnonymousAs,
		Body:        body,
		CreatedAt:   s.clock(),
	}
	review.Replies = append(review.Replies, reply)
	s.record("reply_added", review.ID)
	if err := s.Save(); err != nil {
		return nil, err
	}
	return &review.Replies[len(review.Replies)-1], nil
}

type FlagRequest struct {
	ReviewID   string
	ReviewerID string
	Kind       string
	Note       string
}

func (s *Service) AddFlag(req FlagRequest) (*domain.Flag, error) {
	review := s.state.Review(req.ReviewID)
	if review == nil {
		return nil, ErrReviewNotFound
	}
	req.Kind = strings.TrimSpace(req.Kind)
	if req.Kind == "" {
		return nil, ErrInvalidFlag
	}
	round := s.roundForAssignment(review.AssignmentID)
	link := s.state.Link(review.WorkID, round, req.ReviewerID)
	if link == nil {
		return nil, ErrNoLink
	}
	flag := domain.Flag{
		ID:          shortID("F", review.ID, req.ReviewerID, req.Kind, strconv.Itoa(len(review.Flags)+1)),
		ReviewID:    review.ID,
		ReviewerID:  req.ReviewerID,
		AnonymousAs: link.AnonymousAs,
		Kind:        req.Kind,
		Note:        strings.TrimSpace(req.Note),
		CreatedAt:   s.clock(),
	}
	review.Flags = append(review.Flags, flag)
	s.record("review_flagged", review.ID+":"+req.Kind)
	if err := s.Save(); err != nil {
		return nil, err
	}
	return &review.Flags[len(review.Flags)-1], nil
}

func (s *Service) roundForAssignment(assignmentID string) int {
	if a := s.state.Assignment(assignmentID); a != nil {
		return a.Round
	}
	return 1
}
