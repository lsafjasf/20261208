// Package pipeline enforces the evidence workflow rules:
//
//   - re-transcription only rewrites affected fragments, never the whole set;
//   - unreviewed machine output is staged as pending and cannot replace old
//     evidence until a human approves it;
//   - locked manual excerpts are preserved, with a change notice when the
//     recomputed source text differs.
package pipeline

import (
	"context"
	"errors"
	"fmt"

	"evidencechain/internal/clock"
	"evidencechain/internal/domain"
	"evidencechain/internal/store"
	"evidencechain/internal/transcribe"
)

// Transcriber is the mock ASR boundary.
type Transcriber interface {
	Transcribe(ctx context.Context, seg transcribe.AudioSegment) (domain.MachineTranscript, error)
	ModelVersion() string
}

// Repository is the persistence boundary used by the pipeline.
type Repository interface {
	SaveFragment(ctx context.Context, f domain.Fragment) error
	LoadFragment(ctx context.Context, interviewID, fragmentID string) (domain.Fragment, error)
	ListFragments(ctx context.Context, interviewID string) ([]domain.Fragment, error)
	AppendFragmentID(ctx context.Context, interviewID, fragmentID string) error
	AppendNotice(ctx context.Context, interviewID, fragmentID string, n domain.ChangeNotice) error
	ListNotices(ctx context.Context, interviewID, fragmentID string) ([]domain.ChangeNotice, error)
}

// Pipeline wires the repository, mock transcriber and policy thresholds.
type Pipeline struct {
	Repo                Repository
	ASR                 Transcriber
	Clock               clock.Clock
	ConfidenceThreshold float64
}

// RunReport summarizes one re-transcription run.
type RunReport struct {
	ModelVersion   string   `json:"model_version"`
	Affected       []string `json:"affected_fragment_ids"`
	StagedPending  []string `json:"staged_pending_ids"`
	LockedKept     []string `json:"locked_kept_ids"`
	NewUnreviewed  []string `json:"new_unreviewed_ids"`
	Unchanged      []string `json:"unchanged_ids"`
	NoticesEmitted int      `json:"notices_emitted"`
}

// Ingest performs the baseline transcription. There is no prior evidence yet,
// so the first machine result becomes the active fragment.
func (p *Pipeline) Ingest(ctx context.Context, interviewID string, segs []transcribe.AudioSegment) (RunReport, error) {
	rep := RunReport{ModelVersion: p.ASR.ModelVersion()}
	for _, seg := range segs {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		mt, err := p.ASR.Transcribe(ctx, seg)
		if err != nil {
			return rep, err
		}
		f := domain.Fragment{
			ID:          seg.ID,
			InterviewID: interviewID,
			Span:        seg.Span,
			Anchor:      seg.Anchor,
			Status:      domain.StatusActive,
			Machine:     &mt,
		}
		if err := p.Repo.SaveFragment(ctx, f); err != nil {
			return rep, err
		}
		if err := p.Repo.AppendFragmentID(ctx, interviewID, seg.ID); err != nil {
			return rep, err
		}
		rep.Affected = append(rep.Affected, seg.ID)
	}
	return rep, nil
}

// Retranscribe recomputes machine output and stages every changed result as
// pending. Active evidence and locked human excerpts are never overwritten.
func (p *Pipeline) Retranscribe(ctx context.Context, interviewID string, segs []transcribe.AudioSegment) (RunReport, error) {
	rep := RunReport{ModelVersion: p.ASR.ModelVersion()}

	for _, seg := range segs {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		mt, err := p.ASR.Transcribe(ctx, seg)
		if err != nil {
			return rep, err
		}

		existing, err := p.Repo.LoadFragment(ctx, interviewID, seg.ID)
		if err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				return rep, err
			}
			return rep, p.handleNewSegment(ctx, interviewID, seg, mt, &rep)
		}

		if existing.Machine == nil {
			return rep, fmt.Errorf("fragment %s has no active machine record", seg.ID)
		}
		if existing.Machine.Text == mt.Text {
			rep.Unchanged = append(rep.Unchanged, seg.ID)
			continue // not an affected context: do not touch the fragment files
		}

		rep.Affected = append(rep.Affected, seg.ID)
		rep.StagedPending = append(rep.StagedPending, seg.ID)
		existing.Pending = &mt

		if existing.Human != nil && existing.Human.Locked {
			rep.LockedKept = append(rep.LockedKept, seg.ID)
			if err := p.emitSourceChangeNotice(ctx, interviewID, existing, mt); err != nil {
				return rep, err
			}
			rep.NoticesEmitted++
		}
		if err := p.Repo.SaveFragment(ctx, existing); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

// handleNewSegment stores previously unseen audio as unreviewed pending
// evidence; it never replaces any existing fragment.
func (p *Pipeline) handleNewSegment(ctx context.Context, interviewID string, seg transcribe.AudioSegment, mt domain.MachineTranscript, rep *RunReport) error {
	f := domain.Fragment{
		ID:          seg.ID,
		InterviewID: interviewID,
		Span:        seg.Span,
		Anchor:      seg.Anchor,
		Status:      domain.StatusPending,
		Machine:     &mt,
	}
	if err := p.Repo.SaveFragment(ctx, f); err != nil {
		return err
	}
	if err := p.Repo.AppendFragmentID(ctx, interviewID, seg.ID); err != nil {
		return err
	}
	rep.Affected = append(rep.Affected, seg.ID)
	rep.NewUnreviewed = append(rep.NewUnreviewed, seg.ID)
	return nil
}

func (p *Pipeline) emitSourceChangeNotice(ctx context.Context, interviewID string, f domain.Fragment, mt domain.MachineTranscript) error {
	reason := domain.ReasonAwaitingReview
	if mt.Confidence < p.ConfidenceThreshold {
		reason = domain.ReasonLowConfidenceLocked
	}
	notice := domain.ChangeNotice{
		FragmentID:    f.ID,
		Kind:          domain.NoticeSourceChanged,
		Reason:        reason,
		OldText:       f.Machine.Text,
		NewText:       mt.Text,
		NewConfidence: mt.Confidence,
		ModelVersion:  mt.ModelVersion,
		CreatedAt:     p.Clock.Now(),
	}
	return p.Repo.AppendNotice(ctx, interviewID, f.ID, notice)
}
