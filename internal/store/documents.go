package store

import "peerreview/internal/domain"

type transferAnchorsDocument struct {
	Transfers []domain.Transfer `json:"transfers"`
}

type expiryDecisionsDocument struct {
	Decisions []domain.ExpiryDecision `json:"decisions"`
}

type scoreHistoryDocument struct {
	Records []domain.ScoreRecord `json:"records"`
}

type AnchorClaim struct {
	LinkID       string `json:"linkId"`
	ReviewerID   string `json:"reviewerId"`
	AnonymousAs  string `json:"anonymousAs"`
	WorkID       string `json:"workId"`
	Round        int    `json:"round"`
	AssignmentID string `json:"assignmentId"`
	ReviewID     string `json:"reviewId"`
	AnchorID     string `json:"anchorId"`
	ContentHash  string `json:"contentHash"`
	WorkVersion  int    `json:"workVersion"`
	Status       string `json:"status"`
}

type AssignmentClaim struct {
	LinkID         string                  `json:"linkId"`
	ReviewerID     string                  `json:"reviewerId"`
	AnonymousAs    string                  `json:"anonymousAs"`
	WorkID         string                  `json:"workId"`
	Round          int                     `json:"round"`
	AssignmentID   string                  `json:"assignmentId"`
	Status         string                  `json:"status"`
	CreatedVersion int                     `json:"createdVersion"`
	CurrentVersion int                     `json:"currentVersion"`
	Anchors        []domain.AnchorSnapshot `json:"anchors"`
}

// identityAnchorsDocument keeps the anonymous identity mapping and each
// review's revision anchor in one file so they cannot drift apart.
type identityAnchorsDocument struct {
	Links       []domain.AnonymousLink `json:"links"`
	Assignments []AssignmentClaim      `json:"assignments"`
	Claims      []AnchorClaim          `json:"claims"`
}

func transferAnchorsFrom(state *domain.State) transferAnchorsDocument {
	transfers := state.Transfers
	if transfers == nil {
		transfers = []domain.Transfer{}
	}
	return transferAnchorsDocument{Transfers: transfers}
}

func expiryDecisionsFrom(state *domain.State) expiryDecisionsDocument {
	decisions := state.ExpiryDecisions
	if decisions == nil {
		decisions = []domain.ExpiryDecision{}
	}
	return expiryDecisionsDocument{Decisions: decisions}
}

func scoreHistoryFrom(state *domain.State) scoreHistoryDocument {
	records := state.ScoreHistory
	if records == nil {
		records = []domain.ScoreRecord{}
	}
	return scoreHistoryDocument{Records: records}
}

func identityAnchorsFrom(state *domain.State) identityAnchorsDocument {
	links := state.Links
	if links == nil {
		links = []domain.AnonymousLink{}
	}
	claims := make([]AnchorClaim, 0, len(state.Reviews))
	for _, review := range state.Reviews {
		claims = append(claims, AnchorClaim{
			LinkID:       review.LinkID,
			ReviewerID:   review.ReviewerID,
			AnonymousAs:  review.AnonymousAs,
			WorkID:       review.WorkID,
			Round:        roundForReview(state, review),
			AssignmentID: review.AssignmentID,
			ReviewID:     review.ID,
			AnchorID:     review.Anchor.AnchorID,
			ContentHash:  review.Anchor.ContentHash,
			WorkVersion:  review.Anchor.Version,
			Status:       string(review.Status),
		})
	}
	assignments := make([]AssignmentClaim, 0, len(state.Assignments))
	for _, assignment := range state.Assignments {
		assignments = append(assignments, AssignmentClaim{
			LinkID: assignment.LinkID, ReviewerID: assignment.ReviewerID,
			AnonymousAs: assignment.AnonymousAs, WorkID: assignment.WorkID,
			Round: assignment.Round, AssignmentID: assignment.ID,
			Status:         string(assignment.Status),
			CreatedVersion: assignment.CreatedVersion, CurrentVersion: assignment.CurrentVersion,
			Anchors: assignment.Anchors,
		})
	}
	return identityAnchorsDocument{Links: links, Assignments: assignments, Claims: claims}
}

func roundForReview(state *domain.State, review domain.Review) int {
	if assignment := state.Assignment(review.AssignmentID); assignment != nil {
		return assignment.Round
	}
	return 0
}
