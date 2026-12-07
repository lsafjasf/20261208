package app

import (
	"errors"
	"fmt"
	"time"

	"policyreview/internal/model"
	"policyreview/internal/review"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrForbidden = errors.New("actor role is not permitted")
	ErrConflict  = errors.New("operation conflicts with current state")
	ErrInvalid   = errors.New("invalid request")
)

type Service struct {
	Workspace     *model.Workspace
	Permissions   *model.PermissionDocument
	Supplementals *model.SupplementalDocument
}

type SupplementRequest struct {
	ControlID       string
	AttachmentID    string
	Actor           string
	ActorRole       string
	At              time.Time
	ExpiresAt       *time.Time
	CoveredElements []string
	Note            string
}

type AppealRequest struct {
	ControlID         string
	Actor             string
	ActorRole         string
	Reason            string
	At                time.Time
	RequestedOutcome  model.Outcome
	RequestedDeadline *time.Time
}

type DecisionRequest struct {
	AppealID  string
	Actor     string
	ActorRole string
	Granted   bool
	Note      string
	At        time.Time
}

func (s *Service) Supplement(request SupplementRequest) (model.SupplementalResult, error) {
	if err := s.validate(); err != nil {
		return model.SupplementalResult{}, err
	}
	control := s.Workspace.Control(request.ControlID)
	if control == nil {
		return model.SupplementalResult{}, fmt.Errorf("%w: control %s", ErrNotFound, request.ControlID)
	}
	basis := s.Workspace.Permission(s.Permissions, control.ID, control.Version)
	if basis == nil || !model.Contains(basis.SubmitRoles, request.ActorRole) {
		return model.SupplementalResult{}, fmt.Errorf("%w: submit control %s", ErrForbidden, control.ID)
	}

	result := model.SupplementalResult{
		ID:                 fmt.Sprintf("SUP-%04d", len(s.Supplementals.Results)+1),
		ControlID:          control.ID,
		SubmittedBy:        request.Actor,
		SubmittedAt:        request.At,
		PreviousOutcome:    control.Outcome,
		CurrentOutcome:     control.Outcome,
		AffectedControlIDs: []string{},
		PreviousDeadline:   control.SupplementDeadline,
		CurrentDeadline:    control.SupplementDeadline,
	}
	attachment := s.Workspace.Attachment(request.AttachmentID)
	if attachment == nil {
		result.Result = "rejected"
		result.Reasons = []string{"attachment does not exist"}
		s.Supplementals.Results = append(s.Supplementals.Results, result)
		s.Workspace.Revision++
		s.audit(request.At, "supplement_rejected", control.ID, result.Reasons[0])
		return result, nil
	}
	result.AttachmentID = attachment.ID
	if reason := validBinding(control, attachment, s.Workspace.PolicyVersion); reason != "" {
		result.Result = "rejected"
		result.Reasons = []string{reason}
		s.Supplementals.Results = append(s.Supplementals.Results, result)
		s.Workspace.Revision++
		s.audit(request.At, "supplement_rejected", control.ID, reason)
		return result, nil
	}

	evidence := s.newEvidence(control, attachment, request)
	s.Workspace.Evidence = append(s.Workspace.Evidence, evidence)
	result.EvidenceID = evidence.ID
	control.AttachmentID = attachment.ID
	result.Reopened = s.reopenOnly(control, evidence.ID)
	evaluation := review.Evaluate(s.Workspace, control, request.At)
	control.Binding = evaluation.Binding
	applyEvaluation(control, evaluation, request.At, "supplement:"+evidence.ID)

	result.Result = "accepted"
	result.CurrentOutcome = control.Outcome
	result.AffectedControlIDs = []string{control.ID}
	result.Reasons = []string{evaluation.Reason}
	s.Supplementals.Results = append(s.Supplementals.Results, result)
	s.Workspace.Revision++
	s.audit(request.At, "supplement", control.ID, result.Result+": "+evaluation.Reason)
	return result, nil
}

func (s *Service) FileAppeal(request AppealRequest) (model.Appeal, error) {
	if err := s.validate(); err != nil {
		return model.Appeal{}, err
	}
	if request.Reason == "" {
		return model.Appeal{}, fmt.Errorf("%w: appeal reason is required", ErrInvalid)
	}
	control := s.Workspace.Control(request.ControlID)
	if control == nil {
		return model.Appeal{}, fmt.Errorf("%w: control %s", ErrNotFound, request.ControlID)
	}
	basis := s.Workspace.Permission(s.Permissions, control.ID, control.Version)
	if basis == nil || !model.Contains(basis.AppealRoles, request.ActorRole) {
		return model.Appeal{}, fmt.Errorf("%w: appeal control %s", ErrForbidden, control.ID)
	}
	for _, appeal := range s.Workspace.Appeals {
		if appeal.ControlID == control.ID && appeal.Status == model.AppealPending {
			return model.Appeal{}, fmt.Errorf("%w: pending appeal exists for %s", ErrConflict, control.ID)
		}
	}
	if request.RequestedOutcome == "" {
		request.RequestedOutcome = model.OutcomePassed
	}
	if !request.RequestedOutcome.Valid() {
		return model.Appeal{}, fmt.Errorf("%w: requested outcome %q", ErrInvalid, request.RequestedOutcome)
	}
	appeal := model.Appeal{
		ID:                fmt.Sprintf("APL-%04d", len(s.Workspace.Appeals)+1),
		ControlID:         control.ID,
		ControlVersion:    control.Version,
		Reason:            request.Reason,
		SubmittedBy:       request.Actor,
		SubmittedAt:       request.At,
		Status:            model.AppealPending,
		RequestedOutcome:  request.RequestedOutcome,
		RequestedDeadline: request.RequestedDeadline,
		PreviousOutcome:   control.Outcome,
		PreviousDeadline:  control.SupplementDeadline,
	}
	s.Workspace.Appeals = append(s.Workspace.Appeals, appeal)
	s.Workspace.Revision++
	s.audit(request.At, "appeal_filed", control.ID, appeal.Reason)
	return appeal, nil
}

func (s *Service) Decide(request DecisionRequest) (model.Appeal, error) {
	if err := s.validate(); err != nil {
		return model.Appeal{}, err
	}
	appeal, index, ok := s.findAppeal(request.AppealID)
	if !ok {
		return model.Appeal{}, fmt.Errorf("%w: appeal %s", ErrNotFound, request.AppealID)
	}
	if appeal.Status != model.AppealPending {
		return model.Appeal{}, fmt.Errorf("%w: appeal %s is already decided", ErrConflict, appeal.ID)
	}
	control := s.Workspace.Control(appeal.ControlID)
	if control == nil {
		return model.Appeal{}, fmt.Errorf("%w: control %s", ErrNotFound, appeal.ControlID)
	}
	basis := s.Workspace.Permission(s.Permissions, control.ID, control.Version)
	if basis == nil || !model.Contains(basis.DecideRoles, request.ActorRole) {
		return model.Appeal{}, fmt.Errorf("%w: decide control %s", ErrForbidden, control.ID)
	}

	decidedAt := request.At
	appeal.DecidedBy = request.Actor
	appeal.DecidedAt = &decidedAt
	appeal.DecisionNote = request.Note
	if !request.Granted {
		appeal.Status = model.AppealRejected
		s.Workspace.Appeals[index] = appeal
		s.Workspace.Revision++
		s.audit(request.At, "appeal_rejected", control.ID, request.Note)
		return appeal, nil
	}

	appeal.Status = model.AppealGranted
	if !appeal.RequestedOutcome.Valid() {
		return model.Appeal{}, fmt.Errorf("%w: requested outcome %q", ErrInvalid, appeal.RequestedOutcome)
	}
	control.Outcome = appeal.RequestedOutcome
	control.SupplementDeadline = copyTime(appeal.RequestedDeadline)
	applyAppealOutcome(control, appeal)
	s.Workspace.Appeals[index] = appeal
	s.Workspace.Revision++
	s.audit(request.At, "appeal_granted", control.ID, request.Note)
	return appeal, nil
}

func (s *Service) validate() error {
	if s.Workspace == nil || s.Permissions == nil || s.Supplementals == nil {
		return fmt.Errorf("%w: incomplete service state", ErrInvalid)
	}
	return nil
}

func (s *Service) findAppeal(id string) (model.Appeal, int, bool) {
	for i := range s.Workspace.Appeals {
		if s.Workspace.Appeals[i].ID == id {
			return s.Workspace.Appeals[i], i, true
		}
	}
	return model.Appeal{}, -1, false
}

func (s *Service) newEvidence(control *model.Control, attachment *model.Attachment, request SupplementRequest) model.Evidence {
	return model.Evidence{
		ID:                fmt.Sprintf("EVD-%04d", len(s.Workspace.Evidence)+1),
		ControlID:         control.ID,
		AttachmentID:      attachment.ID,
		AttachmentVersion: attachment.FileVersion,
		ControlVersion:    control.Version,
		PolicyVersion:     s.Workspace.PolicyVersion,
		SubmittedAt:       request.At,
		ExpiresAt:         copyTime(request.ExpiresAt),
		CoveredElements:   append([]string(nil), request.CoveredElements...),
		Note:              request.Note,
	}
}

func validBinding(control *model.Control, attachment *model.Attachment, policyVersion string) string {
	if attachment.ControlID != control.ID {
		return "attachment belongs to a different control"
	}
	if attachment.ControlVersion != control.Version {
		return fmt.Sprintf("attachment targets control version %s, current version is %s",
			attachment.ControlVersion, control.Version)
	}
	if attachment.PolicyVersion != policyVersion {
		return "attachment targets a different policy version"
	}
	return ""
}

func (s *Service) reopenOnly(control *model.Control, evidenceID string) bool {
	if control.Issue == nil {
		return false
	}
	control.Issue.Status = model.IssueReopened
	control.Issue.ReopenBasis = "new evidence " + evidenceID
	control.Issue.ClosedAt = nil
	return true
}

func applyEvaluation(control *model.Control, evaluation review.Evaluation, now time.Time, basis string) {
	if evaluation.Outcome.IsIssue() {
		control.Outcome = evaluation.Outcome
		if control.Issue == nil {
			control.Issue = &model.Issue{
				ID:            control.ID + "-issue",
				Kind:          evaluation.Outcome,
				Status:        model.IssueReopened,
				Summary:       evaluation.Reason,
				Fingerprint:   review.Fingerprint(evaluation),
				FirstDetected: now,
				ReopenBasis:   basis,
			}
		}
		control.Issue.Kind = evaluation.Outcome
		control.Issue.Summary = evaluation.Reason
		control.Issue.Fingerprint = review.Fingerprint(evaluation)
		control.Issue.LastObserved = now
		if control.Issue.Status == model.IssueClosed {
			control.Issue.Status = model.IssueReopened
			control.Issue.ReopenBasis = basis
		}
		return
	}
	control.Outcome = model.OutcomePassed
	if control.Issue != nil && control.Issue.Status != model.IssueClosed {
		control.Issue.Status = model.IssueClosed
		control.Issue.ClosedAt = timePtr(now)
		control.Issue.ClosureBasis = basis
	}
}

func applyAppealOutcome(control *model.Control, appeal model.Appeal) {
	if appeal.RequestedOutcome.IsIssue() {
		if control.Issue == nil {
			control.Issue = &model.Issue{
				ID:            control.ID + "-issue",
				Kind:          appeal.RequestedOutcome,
				Status:        model.IssueReopened,
				Summary:       "appeal granted: " + appeal.Reason,
				FirstDetected: *appeal.DecidedAt,
				ReopenBasis:   appeal.ID,
			}
		}
		control.Issue.Kind = appeal.RequestedOutcome
		control.Issue.Status = model.IssueReopened
		control.Issue.ReopenBasis = "appeal " + appeal.ID
		control.Issue.ClosedAt = nil
		return
	}
	if control.Issue != nil {
		control.Issue.Status = model.IssueClosed
		control.Issue.ClosedAt = appeal.DecidedAt
		control.Issue.ClosureBasis = "appeal " + appeal.ID
	}
}

func (s *Service) audit(at time.Time, action, controlID, detail string) {
	s.Workspace.Audit = append(s.Workspace.Audit, model.AuditEvent{
		ID:         fmt.Sprintf("AUD-%04d", len(s.Workspace.Audit)+1),
		At:         at,
		Action:     action,
		ControlIDs: []string{controlID},
		Detail:     detail,
	})
}

func copyTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func timePtr(value time.Time) *time.Time {
	return &value
}
