package peer

import (
	"fmt"
	"strconv"

	"peerreview/internal/anchor"
	"peerreview/internal/domain"
)

// Transfer handover requires an explicit confirmation of the work version.
// The target assignment is anchored to the confirmed current revision, and the
// completed transfer record keeps every transferred anchor and detached review.
func (s *Service) Transfer(assignmentID, toReviewerID string, confirmVersion int, anchorIDs []string) (*domain.Transfer, *domain.Assignment, error) {
	source := s.state.Assignment(assignmentID)
	if source == nil {
		return nil, nil, ErrAssignmentNotFound
	}
	if source.Status != domain.AssignmentActive {
		return nil, nil, ErrAssignmentClosed
	}
	if source.ReviewerID == toReviewerID {
		return nil, nil, ErrSameReviewer
	}
	_, current, err := s.work(source.WorkID)
	if err != nil {
		return nil, nil, err
	}
	if confirmVersion != current.Version {
		reason := fmt.Sprintf("confirmed v%d, current v%d",
			confirmVersion, current.Version)
		if err := s.recordRejectedTransfer(source, toReviewerID, confirmVersion, current, reason); err != nil {
			return nil, nil, err
		}
		return nil, nil, fmt.Errorf("%w: %s", ErrVersionMismatch, reason)
	}

	anchors, dropped, reanchored, err := s.transferAnchors(source, current, anchorIDs)
	if err != nil {
		return nil, nil, err
	}
	if len(anchors) == 0 {
		return nil, nil, ErrNoAnchors
	}

	targetLink := s.ensureLink(source.WorkID, source.Round, toReviewerID)
	target := s.state.ActiveAssignment(source.WorkID, source.Round, toReviewerID)
	if target == nil {
		target = s.state.AssignmentForKey(source.WorkID, source.Round, toReviewerID)
	}
	fromID := source.ID
	fromWorkID := source.WorkID
	fromRound := source.Round
	fromReviewerID := source.ReviewerID
	fromAnonymousAs := source.AnonymousAs
	if target == nil {
		at := s.clock()
		target = &domain.Assignment{
			ID:             s.newAssignmentID(fromWorkID, toReviewerID, fromRound),
			WorkID:         fromWorkID,
			ReviewerID:     toReviewerID,
			LinkID:         targetLink.ID,
			AnonymousAs:    targetLink.AnonymousAs,
			Round:          fromRound,
			CreatedVersion: current.Version,
			CurrentVersion: current.Version,
			Anchors:        append([]domain.AnchorSnapshot(nil), anchors...),
			Status:         domain.AssignmentActive,
			CreatedAt:      at,
			UpdatedAt:      at,
		}
		s.state.Assignments = append(s.state.Assignments, *target)
		target = &s.state.Assignments[len(s.state.Assignments)-1]
	} else {
		target.Status = domain.AssignmentActive
		target.Anchors = mergeAnchors(target.Anchors, anchors)
		target.StaleAnchorIDs = anchor.Stale(target.Anchors, current)
		target.CurrentVersion = current.Version
		target.UpdatedAt = s.clock()
	}

	detached := make([]string, 0)
	for _, review := range s.state.ReviewsFor(fromID) {
		detached = append(detached, review.ID)
	}
	source = s.state.Assignment(fromID)
	source.Status = domain.AssignmentTransferred
	source.UpdatedAt = s.clock()

	at := s.clock()
	transfer := domain.Transfer{
		ID:                  shortID("T", fromID, toReviewerID, strconv.Itoa(current.Version), at.Format("2006-01-02T15:04:05.000000000Z07:00")),
		WorkID:              fromWorkID,
		Status:              "confirmed",
		Reason:              "confirmed current version",
		FromAssignmentID:    fromID,
		FromReviewerID:      fromReviewerID,
		FromAnonymousAs:     fromAnonymousAs,
		ToAssignmentID:      target.ID,
		ToReviewerID:        toReviewerID,
		ToAnonymousAs:       target.AnonymousAs,
		ConfirmedVersion:    current.Version,
		CurrentVersion:      current.Version,
		Anchors:             anchors,
		DroppedAnchorIDs:    dropped,
		ReanchoredAnchorIDs: reanchored,
		DetachedReviewIDs:   detached,
		CreatedAt:           at,
	}
	s.state.Transfers = append(s.state.Transfers, transfer)
	s.record("transfer_confirmed", transfer.ID)
	if err := s.refreshScores("assignment_transferred"); err != nil {
		return nil, nil, err
	}
	if err := s.Save(); err != nil {
		return nil, nil, err
	}
	return &s.state.Transfers[len(s.state.Transfers)-1], target, nil
}

func (s *Service) recordRejectedTransfer(source *domain.Assignment, toReviewerID string,
	confirmed int, current domain.WorkRevision, reason string,
) error {
	at := s.clock()
	toAlias := ""
	if link := s.state.Link(source.WorkID, source.Round, toReviewerID); link != nil {
		toAlias = link.AnonymousAs
	}
	record := domain.Transfer{
		ID:               shortID("T", source.ID, toReviewerID, strconv.Itoa(confirmed), "rejected", at.Format("2006-01-02T15:04:05.000000000Z07:00")),
		WorkID:           source.WorkID,
		Status:           "rejected",
		Reason:           reason,
		FromAssignmentID: source.ID,
		FromReviewerID:   source.ReviewerID,
		FromAnonymousAs:  source.AnonymousAs,
		ToReviewerID:     toReviewerID,
		ToAnonymousAs:    toAlias,
		ConfirmedVersion: confirmed,
		CurrentVersion:   current.Version,
		Anchors:          append([]domain.AnchorSnapshot(nil), source.Anchors...),
		CreatedAt:        at,
	}
	s.state.Transfers = append(s.state.Transfers, record)
	s.record("transfer_rejected", record.ID)
	return s.Save()
}

func (s *Service) transferAnchors(source *domain.Assignment, current domain.WorkRevision, requested []string) (
	[]domain.AnchorSnapshot, []string, []string, error,
) {
	want := make(map[string]bool, len(requested))
	for _, id := range requested {
		want[id] = true
	}
	index := anchor.Index(current)
	anchors := make([]domain.AnchorSnapshot, 0, len(source.Anchors))
	dropped := make([]string, 0)
	reanchored := make([]string, 0)
	for _, claim := range source.Anchors {
		if len(want) > 0 && !want[claim.AnchorID] {
			continue
		}
		p, ok := index[claim.AnchorID]
		if !ok {
			dropped = append(dropped, claim.AnchorID)
			continue
		}
		if p.ContentHash != claim.ContentHash {
			reanchored = append(reanchored, claim.AnchorID)
		}
		anchors = append(anchors, anchor.SnapshotOf(p, current.Version))
	}
	for id := range want {
		found := false
		for _, claim := range source.Anchors {
			if claim.AnchorID == id {
				found = true
				break
			}
		}
		if !found {
			return nil, nil, nil, fmt.Errorf("%w: %s is not assigned to %s",
				ErrAnchorMissing, id, source.ID)
		}
	}
	return anchors, dropped, reanchored, nil
}

func mergeAnchors(existing, incoming []domain.AnchorSnapshot) []domain.AnchorSnapshot {
	seen := make(map[string]int, len(existing))
	out := append([]domain.AnchorSnapshot(nil), existing...)
	for i, claim := range out {
		seen[claim.AnchorID] = i
	}
	for _, claim := range incoming {
		if i, ok := seen[claim.AnchorID]; ok {
			out[i] = claim
			continue
		}
		seen[claim.AnchorID] = len(out)
		out = append(out, claim)
	}
	return out
}
