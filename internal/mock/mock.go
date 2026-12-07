package mock

import (
	"time"

	"policyreview/internal/model"
	"policyreview/internal/store"
)

const (
	PolicyID      = "POL-2026.12"
	PolicyVersion = "2026.12"
)

func NewBundle() *store.Bundle {
	return &store.Bundle{
		Workspace:     workspace(),
		Permissions:   permissions(),
		Supplementals: &model.SupplementalDocument{SchemaVersion: model.SchemaVersion, PolicyID: PolicyID, Results: []model.SupplementalResult{}},
	}
}

func workspace() *model.Workspace {
	return &model.Workspace{
		SchemaVersion: model.SchemaVersion,
		PolicyID:      PolicyID,
		PolicyVersion: PolicyVersion,
		Revision:      1,
		Controls: []*model.Control{
			{
				ID:                 "CTL-001",
				Clause:             "数据留存与删除方法",
				Title:              "留存计划与删除方法",
				Version:            "v2",
				AttachmentID:       "ATT-001",
				SupplementDeadline: date(2027, 1, 10),
			},
			{
				ID:                 "CTL-002",
				Clause:             "个人信息删除义务",
				Title:              "删除流程与审计记录",
				Version:            "v2",
				AttachmentID:       "ATT-002",
				SupplementDeadline: date(2026, 12, 20),
			},
			{
				ID:                 "CTL-003",
				Clause:             "告知与撤回同意",
				Title:              "告知渠道与撤回渠道",
				Version:            "v2",
				AttachmentID:       "ATT-003",
				SupplementDeadline: date(2026, 12, 18),
			},
			{
				ID:                 "CTL-004",
				Clause:             "第三方共享清单",
				Title:              "第三方共享授权与清单",
				Version:            "v2",
				SupplementDeadline: date(2026, 12, 25),
			},
			{
				ID:                 "CTL-005",
				Clause:             "删除义务（与 CTL-002 相似条款）",
				Title:              "删除例外与审计留痕",
				Version:            "v2",
				AttachmentID:       "ATT-005",
				SupplementDeadline: date(2026, 12, 22),
			},
		},
		Attachments: []model.Attachment{
			{
				ID: "ATT-001", ControlID: "CTL-001", ControlVersion: "v2", PolicyVersion: PolicyVersion,
				FileVersion: "v3", ExpiresAt: date(2027, 6, 30),
				Summary:          "留存计划表与删除方法说明",
				RequiredElements: []string{"retention_schedule", "deletion_method"},
			},
			{
				ID: "ATT-002", ControlID: "CTL-002", ControlVersion: "v2", PolicyVersion: PolicyVersion,
				FileVersion: "v2", ExpiresAt: date(2026, 11, 30),
				Summary:          "2025 年删除流程，已过期",
				RequiredElements: []string{"deletion_process", "audit_log"},
			},
			{
				ID: "ATT-002B", ControlID: "CTL-002", ControlVersion: "v2", PolicyVersion: PolicyVersion,
				FileVersion: "v3", ExpiresAt: date(2027, 6, 30),
				Summary:          "2026 年补证：删除流程与审计记录",
				RequiredElements: []string{"deletion_process", "audit_log"},
			},
			{
				ID: "ATT-003", ControlID: "CTL-003", ControlVersion: "v2", PolicyVersion: PolicyVersion,
				FileVersion: "v1", ExpiresAt: date(2027, 1, 31),
				Summary:          "告知书只说明通知渠道，未说明撤回渠道",
				RequiredElements: []string{"notice_channel", "withdrawal_channel"},
			},
			{
				ID: "ATT-005", ControlID: "CTL-005", ControlVersion: "v1", PolicyVersion: PolicyVersion,
				FileVersion: "v4", ExpiresAt: date(2027, 3, 31),
				Summary:          "旧版控制项附件，控制项已升级到 v2",
				RequiredElements: []string{"exception_scope", "audit_log"},
			},
		},
		Evidence: []model.Evidence{
			{
				ID: "EVD-001", ControlID: "CTL-001", AttachmentID: "ATT-001", AttachmentVersion: "v3",
				ControlVersion: "v2", PolicyVersion: PolicyVersion, SubmittedAt: stamp(2026, 11, 1),
				ExpiresAt:       date(2027, 6, 30),
				CoveredElements: []string{"retention_schedule", "deletion_method"},
			},
			{
				ID: "EVD-002", ControlID: "CTL-002", AttachmentID: "ATT-002", AttachmentVersion: "v2",
				ControlVersion: "v2", PolicyVersion: PolicyVersion, SubmittedAt: stamp(2026, 1, 15),
				ExpiresAt:       date(2026, 11, 30),
				CoveredElements: []string{"deletion_process", "audit_log"},
			},
			{
				ID: "EVD-003", ControlID: "CTL-003", AttachmentID: "ATT-003", AttachmentVersion: "v1",
				ControlVersion: "v2", PolicyVersion: PolicyVersion, SubmittedAt: stamp(2026, 11, 20),
				CoveredElements: []string{"notice_channel"},
			},
			{
				ID: "EVD-005", ControlID: "CTL-005", AttachmentID: "ATT-005", AttachmentVersion: "v4",
				ControlVersion: "v1", PolicyVersion: PolicyVersion, SubmittedAt: stamp(2026, 10, 1),
				ExpiresAt:       date(2027, 3, 31),
				CoveredElements: []string{"exception_scope", "audit_log"},
			},
		},
		Scans:   []model.Scan{},
		Appeals: []model.Appeal{},
		Audit:   []model.AuditEvent{},
	}
}

func permissions() *model.PermissionDocument {
	basis := "制度审核授权矩阵 REV-2026-02 §4.2：条款 owner 可补证/申诉，合规经理可裁决"
	doc := &model.PermissionDocument{
		SchemaVersion: model.SchemaVersion,
		PolicyID:      PolicyID,
		Controls:      make([]model.PermissionBasis, 0, 5),
	}
	for _, controlID := range []string{"CTL-001", "CTL-002", "CTL-003", "CTL-004", "CTL-005"} {
		doc.Controls = append(doc.Controls, model.PermissionBasis{
			ControlID:   controlID,
			Version:     "v2",
			SubmitRoles: []string{"policy_owner"},
			AppealRoles: []string{"policy_owner", "control_owner"},
			DecideRoles: []string{"compliance_manager"},
			Basis:       basis,
			UpdatedAt:   stamp(2026, 12, 1),
		})
	}
	return doc
}

func date(year int, month time.Month, day int) *time.Time {
	value := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	return &value
}

func stamp(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}
