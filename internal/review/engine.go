package review

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"policyreview/internal/model"
)

type Evaluation struct {
	Outcome model.Outcome
	Reason  string
	Binding model.BindingCheck
}

type ScanSummary struct {
	Scan   model.Scan
	ByKind map[model.Outcome]int
}

func Evaluate(workspace *model.Workspace, control *model.Control, now time.Time) Evaluation {
	binding := checkBinding(workspace, control, now)
	if binding.Status == model.BindingNoAttachment {
		return Evaluation{Outcome: model.OutcomeMissing, Reason: "control has no attachment", Binding: binding}
	}
	if binding.Status != model.BindingMatched {
		return Evaluation{Outcome: model.OutcomeVersionMismatch, Reason: binding.Reason, Binding: binding}
	}

	attachment := workspace.Attachment(binding.AttachmentID)
	if attachment == nil {
		binding.Status = model.BindingNoAttachment
		return Evaluation{Outcome: model.OutcomeMissing, Reason: "bound attachment is absent", Binding: binding}
	}

	evidence := matchingEvidence(workspace, control, attachment)
	if len(evidence) == 0 {
		return Evaluation{Outcome: model.OutcomeMissing, Reason: "attachment has no matching evidence", Binding: binding}
	}
	if attachment.ExpiresAt != nil && !attachment.ExpiresAt.After(now) {
		return Evaluation{Outcome: model.OutcomeExpiredEvidence, Reason: "attachment evidence expired", Binding: binding}
	}

	valid := make([]model.Evidence, 0, len(evidence))
	for _, item := range evidence {
		if item.ExpiresAt != nil && !item.ExpiresAt.After(now) {
			continue
		}
		valid = append(valid, item)
	}
	if len(valid) == 0 {
		return Evaluation{Outcome: model.OutcomeExpiredEvidence, Reason: "all evidence for attachment expired", Binding: binding}
	}

	covered := make(map[string]bool)
	for _, item := range valid {
		for _, element := range item.CoveredElements {
			covered[element] = true
		}
	}
	for _, required := range attachment.RequiredElements {
		if !covered[required] {
			return Evaluation{
				Outcome: model.OutcomeInsufficientExplanation,
				Reason:  fmt.Sprintf("required element %q is not covered", required),
				Binding: binding,
			}
		}
	}

	return Evaluation{Outcome: model.OutcomePassed, Reason: "version-matched, unexpired evidence covers all required elements", Binding: binding}
}

func checkBinding(workspace *model.Workspace, control *model.Control, now time.Time) model.BindingCheck {
	check := model.BindingCheck{
		ControlID:      control.ID,
		ControlVersion: control.Version,
		CheckedAt:      now,
		Status:         model.BindingNoAttachment,
	}
	if control.AttachmentID != "" {
		attachment := workspace.Attachment(control.AttachmentID)
		if attachment == nil {
			check.Reason = "bound attachment is absent"
			return check
		}
		return bindingFor(control, attachment, workspace.PolicyVersion, check)
	}

	var mismatch *model.Attachment
	for i := range workspace.Attachments {
		attachment := &workspace.Attachments[i]
		if attachment.ControlID != control.ID {
			continue
		}
		if attachment.ControlVersion != control.Version {
			if mismatch == nil {
				mismatch = attachment
			}
			continue
		}
		return bindingFor(control, attachment, workspace.PolicyVersion, check)
	}
	if mismatch != nil {
		check.AttachmentID = mismatch.ID
		check.AttachmentControlVer = mismatch.ControlVersion
		check.AttachmentPolicyVer = mismatch.PolicyVersion
		check.Status = model.BindingVersionMismatch
		check.Reason = fmt.Sprintf("attachment %s targets control version %s, current version is %s",
			mismatch.ID, mismatch.ControlVersion, control.Version)
	}
	return check
}

func bindingFor(control *model.Control, attachment *model.Attachment, policyVersion string, check model.BindingCheck) model.BindingCheck {
	check.AttachmentID = attachment.ID
	check.AttachmentControlVer = attachment.ControlVersion
	check.AttachmentPolicyVer = attachment.PolicyVersion
	if attachment.ControlID != control.ID {
		check.Status = model.BindingVersionMismatch
		check.Reason = "attachment belongs to a different control"
		return check
	}
	if attachment.ControlVersion != control.Version {
		check.Status = model.BindingVersionMismatch
		check.Reason = fmt.Sprintf("attachment %s targets control version %s, current version is %s",
			attachment.ID, attachment.ControlVersion, control.Version)
		return check
	}
	if attachment.PolicyVersion != policyVersion {
		check.Status = model.BindingPolicyMismatch
		check.Reason = "attachment policy version does not match the current policy"
		return check
	}
	check.Status = model.BindingMatched
	check.Reason = ""
	return check
}

func matchingEvidence(workspace *model.Workspace, control *model.Control, attachment *model.Attachment) []model.Evidence {
	result := make([]model.Evidence, 0)
	for _, item := range workspace.Evidence {
		if item.ControlID != control.ID || item.AttachmentID != attachment.ID {
			continue
		}
		if item.ControlVersion != control.Version ||
			item.AttachmentVersion != attachment.FileVersion ||
			item.PolicyVersion != workspace.PolicyVersion {
			continue
		}
		result = append(result, item)
	}
	return result
}

func Fingerprint(evaluation Evaluation) string {
	payload := fmt.Sprintf("%s|%s|%s|%s|%s", evaluation.Outcome, evaluation.Binding.AttachmentID,
		evaluation.Binding.AttachmentControlVer, evaluation.Binding.AttachmentPolicyVer, evaluation.Reason)
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:12])
}
