package review_test

import (
	"testing"
	"time"

	"policyreview/internal/mock"
	"policyreview/internal/model"
	"policyreview/internal/review"
)

func TestEvaluateSeparatesIssueKinds(t *testing.T) {
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		attachment *model.Attachment
		evidence   *model.Evidence
		want       model.Outcome
	}{
		{
			name: "explicit missing",
			want: model.OutcomeMissing,
		},
		{
			name:       "control attachment version mismatch",
			attachment: attachment("v1", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), []string{"a"}),
			evidence:   evidence("v1", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), []string{"a"}),
			want:       model.OutcomeVersionMismatch,
		},
		{
			name:       "expired evidence",
			attachment: attachment("v2", time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), []string{"a"}),
			evidence:   evidence("v2", time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), []string{"a"}),
			want:       model.OutcomeExpiredEvidence,
		},
		{
			name:       "insufficient explanation",
			attachment: attachment("v2", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), []string{"a", "b"}),
			evidence:   evidence("v2", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), []string{"a"}),
			want:       model.OutcomeInsufficientExplanation,
		},
		{
			name:       "version matched and complete",
			attachment: attachment("v2", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), []string{"a"}),
			evidence:   evidence("v2", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), []string{"a"}),
			want:       model.OutcomePassed,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			workspace := workspaceFor(test.attachment, test.evidence)
			got := review.Evaluate(workspace, workspace.Controls[0], now)
			if got.Outcome != test.want {
				t.Fatalf("outcome = %s, want %s (%s)", got.Outcome, test.want, got.Reason)
			}
		})
	}
}

func TestClosedIssueIsNotRecountedByRepeatedScan(t *testing.T) {
	bundle := mock.NewBundle()
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	first := review.RunScan(bundle.Workspace, now)
	if first.Scan.NewIssues != 4 {
		t.Fatalf("first scan new issues = %d, want 4", first.Scan.NewIssues)
	}
	control := bundle.Workspace.Control("CTL-004")
	control.Issue.Status = model.IssueClosed
	control.Outcome = model.OutcomePassed

	second := review.RunScan(bundle.Workspace, now.Add(time.Minute))
	if second.Scan.NewIssues != 0 {
		t.Fatalf("repeated scan recounted %d issues", second.Scan.NewIssues)
	}
	if second.Scan.IgnoredClosed == 0 {
		t.Fatalf("repeated scan did not report an ignored closed issue")
	}
	if control.Issue.Status != model.IssueClosed || control.Outcome != model.OutcomePassed {
		t.Fatalf("closed issue was reopened or its outcome changed")
	}
	if control.Issue.Occurrences != 1 {
		t.Fatalf("closed issue occurrences = %d, want 1", control.Issue.Occurrences)
	}
}

func workspaceFor(attachment *model.Attachment, evidence *model.Evidence) *model.Workspace {
	workspace := &model.Workspace{
		SchemaVersion: model.SchemaVersion,
		PolicyID:      "POL-TEST",
		PolicyVersion: "2026.12",
		Controls: []*model.Control{{
			ID:      "CTL-T",
			Clause:  "test clause",
			Title:   "test control",
			Version: "v2",
		}},
		Attachments: []model.Attachment{},
		Evidence:    []model.Evidence{},
	}
	if attachment != nil {
		workspace.Attachments = append(workspace.Attachments, *attachment)
		workspace.Controls[0].AttachmentID = attachment.ID
	}
	if evidence != nil {
		workspace.Evidence = append(workspace.Evidence, *evidence)
	}
	return workspace
}

func attachment(controlVersion string, expires time.Time, required []string) *model.Attachment {
	return &model.Attachment{
		ID:               "ATT-T",
		ControlID:        "CTL-T",
		ControlVersion:   controlVersion,
		PolicyVersion:    "2026.12",
		FileVersion:      "v3",
		ExpiresAt:        &expires,
		Summary:          "test attachment",
		RequiredElements: required,
	}
}

func evidence(controlVersion string, expires time.Time, covered []string) *model.Evidence {
	return &model.Evidence{
		ID:                "EVD-T",
		ControlID:         "CTL-T",
		AttachmentID:      "ATT-T",
		AttachmentVersion: "v3",
		ControlVersion:    controlVersion,
		PolicyVersion:     "2026.12",
		SubmittedAt:       time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		ExpiresAt:         &expires,
		CoveredElements:   covered,
	}
}
