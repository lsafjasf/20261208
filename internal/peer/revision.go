package peer

import (
	"fmt"
	"strings"
	"time"

	"peerreview/internal/anchor"
	"peerreview/internal/domain"
)

// Revise appends a new immutable work revision, then rechecks every live
// review against its anchor. Unchanged paragraphs stay valid; changed or
// removed paragraphs expire the review while keeping its full history.
func (s *Service) Revise(workID, note string, paragraphs []domain.Paragraph) (*domain.WorkRevision, []domain.ExpiryDecision, error) {
	w, current, err := s.work(workID)
	if err != nil {
		return nil, nil, err
	}
	if len(paragraphs) == 0 {
		return nil, nil, ErrNoAnchors
	}
	seen := make(map[string]bool, len(paragraphs))
	clean := make([]domain.Paragraph, 0, len(paragraphs))
	for i, p := range paragraphs {
		id := strings.TrimSpace(p.AnchorID)
		if id == "" {
			return nil, nil, fmt.Errorf("paragraph %d has empty anchor id", i+1)
		}
		if seen[id] {
			return nil, nil, fmt.Errorf("duplicate anchor id %q", id)
		}
		seen[id] = true
		text := strings.TrimSpace(p.Text)
		clean = append(clean, domain.Paragraph{
			AnchorID:    id,
			Index:       i + 1,
			Text:        text,
			ContentHash: domain.HashText(text),
		})
	}

	at := s.clock()
	nextVersion := current.Version + 1
	revision := domain.WorkRevision{
		WorkID:     workID,
		Version:    nextVersion,
		Note:       strings.TrimSpace(note),
		Paragraphs: clean,
		CreatedAt:  at,
	}
	w.Revisions = append(w.Revisions, revision)
	w.CurrentVersion = nextVersion

	decisions := s.recheckReviews(workID, revision, at)
	s.updateAssignmentsForRevision(workID, revision, at)
	s.record("work_revised", fmt.Sprintf("%s@v%d", workID, nextVersion))
	if err := s.refreshScores("work_revision"); err != nil {
		return nil, nil, err
	}
	if err := s.Save(); err != nil {
		return nil, nil, err
	}
	saved := w.Revisions[len(w.Revisions)-1]
	return &saved, decisions, nil
}

func (s *Service) recheckReviews(workID string, revision domain.WorkRevision, at time.Time) []domain.ExpiryDecision {
	index := anchor.Index(revision)
	decisions := make([]domain.ExpiryDecision, 0, len(s.state.Reviews))
	for i := range s.state.Reviews {
		review := &s.state.Reviews[i]
		if review.WorkID != workID || review.Status == domain.ReviewExpired {
			continue
		}
		decision := domain.ExpiryDecision{
			ReviewID:     review.ID,
			AssignmentID: review.AssignmentID,
			WorkID:       review.WorkID,
			AnchorID:     review.Anchor.AnchorID,
			FromVersion:  review.Anchor.Version,
			ToVersion:    revision.Version,
			OldHash:      review.Anchor.ContentHash,
			CheckedAt:    at,
			Decision:     "valid",
			Reason:       "anchor_unchanged",
		}
		p, exists := index[review.Anchor.AnchorID]
		switch {
		case !exists:
			decision.Decision = "expired"
			decision.Reason = "paragraph_removed"
		default:
			decision.NewHash = p.ContentHash
			if p.ContentHash != review.Anchor.ContentHash {
				decision.Decision = "expired"
				decision.Reason = "content_changed"
			}
		}
		if decision.Decision == "expired" {
			review.Status = domain.ReviewExpired
			review.Expiry = &domain.ExpiryInfo{
				Reason: decision.Reason, AtVersion: revision.Version, CheckedAt: at,
			}
			s.record("review_expired", review.ID+":"+decision.Reason)
		}
		review.LastCheckedVersion = revision.Version
		review.LastCheckedAt = &at
		decisions = append(decisions, decision)
		s.state.ExpiryDecisions = append(s.state.ExpiryDecisions, decision)
	}
	return decisions
}

func (s *Service) updateAssignmentsForRevision(workID string, revision domain.WorkRevision, at time.Time) {
	for i := range s.state.Assignments {
		assignment := &s.state.Assignments[i]
		if assignment.WorkID != workID || assignment.Status != domain.AssignmentActive {
			continue
		}
		assignment.CurrentVersion = revision.Version
		assignment.StaleAnchorIDs = anchor.Stale(assignment.Anchors, revision)
		assignment.UpdatedAt = at
	}
}
