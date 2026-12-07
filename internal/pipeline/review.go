package pipeline

import (
	"context"
	"errors"
	"fmt"

	"evidencechain/internal/domain"
)

// ErrNoPending is returned when approval is requested without staged output.
var ErrNoPending = errors.New("no pending transcription to review")

// ErrLocked is returned when an operation would alter a locked excerpt.
var ErrLocked = errors.New("human excerpt is locked")

// ConfirmExcerpt attaches a human confirmed excerpt with a viewpoint.
// The excerpt is locked whenever the active machine confidence is below the
// pipeline threshold, because low-confidence transcription must not be
// trusted to overwrite manual work on a later run.
func (p *Pipeline) ConfirmExcerpt(ctx context.Context, interviewID, fragmentID, reviewer, text, viewpoint string) (domain.Fragment, error) {
	f, err := p.Repo.LoadFragment(ctx, interviewID, fragmentID)
	if err != nil {
		return domain.Fragment{}, err
	}
	if f.Human != nil && f.Human.Locked {
		return domain.Fragment{}, fmt.Errorf("fragment %s: %w", fragmentID, ErrLocked)
	}
	locked := false
	if f.Machine != nil && f.Machine.Confidence < p.ConfidenceThreshold {
		locked = true
	}
	f.Human = &domain.HumanExcerpt{
		Text:        text,
		Viewpoint:   viewpoint,
		Reviewer:    reviewer,
		ConfirmedAt: p.Clock.Now(),
		Locked:      locked,
	}
	if err := p.Repo.SaveFragment(ctx, f); err != nil {
		return domain.Fragment{}, err
	}
	return f, nil
}

// Approve promotes the pending machine record to active evidence.
func (p *Pipeline) Approve(ctx context.Context, interviewID, fragmentID string) (domain.Fragment, error) {
	f, err := p.Repo.LoadFragment(ctx, interviewID, fragmentID)
	if err != nil {
		return domain.Fragment{}, err
	}
	if f.Pending == nil {
		return domain.Fragment{}, fmt.Errorf("fragment %s: %w", fragmentID, ErrNoPending)
	}
	if f.Human != nil && f.Human.Locked {
		return domain.Fragment{}, fmt.Errorf("fragment %s: %w", fragmentID, ErrLocked)
	}
	f.Machine = f.Pending
	f.Pending = nil
	f.Status = domain.StatusActive
	if err := p.Repo.SaveFragment(ctx, f); err != nil {
		return domain.Fragment{}, err
	}
	return f, nil
}

// Reject discards pending output and keeps the existing evidence untouched.
func (p *Pipeline) Reject(ctx context.Context, interviewID, fragmentID string) (domain.Fragment, error) {
	f, err := p.Repo.LoadFragment(ctx, interviewID, fragmentID)
	if err != nil {
		return domain.Fragment{}, err
	}
	if f.Pending == nil {
		return domain.Fragment{}, fmt.Errorf("fragment %s: %w", fragmentID, ErrNoPending)
	}
	f.Pending = nil
	if err := p.Repo.SaveFragment(ctx, f); err != nil {
		return domain.Fragment{}, err
	}
	return f, nil
}
