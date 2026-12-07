package service

import (
	"fmt"
	"time"

	"attribution/internal/domain"
	"attribution/internal/gate"
	"attribution/internal/store"
)

// ConfirmOptions is one human fixation attempt.
type ConfirmOptions struct {
	CaseID      string
	Cause       string
	EvidenceIDs []string
	Reviewer    string
	Note        string
	At          time.Time
}

// Confirm runs the window+source gate, persists the separate confirmation
// chain document and updates the case. A rejected attempt records a gap and
// returns the case to pending review; a later accepted re-confirmation
// fixes the cause without deleting earlier attempts.
func (s *Service) Confirm(opts ConfirmOptions) (*domain.Confirmation, *domain.Case, error) {
	c := store.FindCase(s.Store, opts.CaseID)
	if c == nil {
		return nil, nil, fmt.Errorf("unknown case %s", opts.CaseID)
	}
	if !validCause(opts.Cause) {
		return nil, nil, fmt.Errorf("unknown cause %q", opts.Cause)
	}
	if len(opts.EvidenceIDs) == 0 {
		return nil, nil, fmt.Errorf("confirmation requires at least one evidence id")
	}

	run := store.LatestRunForCase(s.Store, c)
	_, seq := store.NextConfirmationID(s.Store)
	previousID := store.PreviousConfirmationForCase(s.Store, c.CaseID)

	result := gate.Evaluate(gate.Input{
		Case:          c,
		Run:           run,
		Cause:         opts.Cause,
		CitedEvidence: opts.EvidenceIDs,
		Reviewer:      opts.Reviewer,
		Note:          opts.Note,
		SubmittedAt:   opts.At,
		PreviousID:    previousID,
		Seq:           seq,
		AllEvidence:   s.Store.Evidence,
	})
	conf := result.Confirmation

	c.ConfirmationIDs = append(c.ConfirmationIDs, conf.ConfirmationID)
	c.UpdatedAt = opts.At
	if conf.Accepted {
		c.Status = domain.CaseConfirmed
		c.FixedCause = opts.Cause
		c.FixedExplanationSeq = conf.ExplanationSeq
		c.History = append(c.History, domain.HistoryEvent{
			At:             opts.At,
			Kind:           domain.HistoryConfirmAccepted,
			RunID:          c.CurrentRunID,
			ConfirmationID: conf.ConfirmationID,
			Note: fmt.Sprintf("复核人 %s 凭 %s 固定原因 %s（合格证据 %s）",
				opts.Reviewer, conf.ConfirmationID, opts.Cause, gate.FormatEvidenceIDs(conf.QualifyingEvidenceIDs)),
		})
	} else {
		c.Status = domain.CasePending
		c.Gaps = append(c.Gaps, domain.Gap{
			At:                opts.At,
			ConfirmationID:    conf.ConfirmationID,
			Cause:             opts.Cause,
			CitedEvidenceIDs:  append([]string{}, opts.EvidenceIDs...),
			MissingDimensions: result.MissingDims,
			Detail:            gate.JoinGaps(result.GapDetails),
		})
		c.History = append(c.History, domain.HistoryEvent{
			At:             opts.At,
			Kind:           domain.HistoryConfirmRejected,
			RunID:          c.CurrentRunID,
			ConfirmationID: conf.ConfirmationID,
			Note: fmt.Sprintf("闸门拒绝固定 %s：%d 项缺口，案例回到待复核",
				opts.Cause, len(result.GapDetails)),
		})
	}

	s.Store.Confirmations = append(s.Store.Confirmations, conf)
	if err := s.Writer.WriteConfirmation(conf); err != nil {
		return nil, c, err
	}
	if err := s.persist(); err != nil {
		return nil, c, err
	}
	return &conf, c, nil
}

func validCause(cause string) bool {
	for _, c := range domain.CauseOrder {
		if c == cause {
			return true
		}
	}
	return false
}
