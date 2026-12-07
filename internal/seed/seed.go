package seed

import (
	"time"

	"evidenceledger/internal/domain"
	"evidenceledger/internal/store"
)

var baseTime = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

// Registry 构造演示台账，覆盖四类典型状态：
// 已覆盖且负责人确认、证据齐但未确认、附件版本替换后旧引用失效、仅摘要无具体证据。
func Registry() *domain.Registry {
	return &domain.Registry{
		Clauses: []domain.Clause{
			{ID: "clause-sec", Title: "安全管理条款", MetricIDs: []string{"m-access", "m-audit", "m-summary"},
				Description: "申请书第三章约定的安全控制要求"},
			{ID: "clause-ops", Title: "运维保障条款", MetricIDs: []string{"m-backup"},
				Description: "申请书第五章约定的运维要求"},
		},
		Metrics: []domain.Metric{
			{ID: "m-access", ClauseID: "clause-sec", Name: "访问控制", Owner: "张敏"},
			{ID: "m-audit", ClauseID: "clause-sec", Name: "审计追踪", Owner: "李伟"},
			{ID: "m-backup", ClauseID: "clause-ops", Name: "备份恢复", Owner: "王芳"},
			{ID: "m-summary", ClauseID: "clause-sec", Name: "摘要声明指标", Owner: "陈杰"},
		},
		Claims: []domain.Claim{
			{ID: "c-access-1", MetricID: "m-access", Text: "系统按角色实施最小权限访问控制"},
			{ID: "c-audit-1", MetricID: "m-audit", Text: "关键操作全部留存审计日志"},
			{ID: "c-audit-2", MetricID: "m-audit", Text: "审计日志保留期不少于六个月"},
			{ID: "c-backup-1", MetricID: "m-backup", Text: "数据库每日增量备份并可恢复演练"},
			{ID: "c-summary-1", MetricID: "m-summary", Text: "系统具备行业领先的安全能力", InSummary: true},
		},
		Sections: []domain.Section{
			{ID: "s-3-2", Number: "3.2", Title: "访问控制设计", MetricID: "m-access"},
			{ID: "s-4-1", Number: "4.1", Title: "审计日志", MetricID: "m-audit"},
		},
		Attachments: []domain.Attachment{
			{ID: "att-policy", Name: "权限策略附件.pdf", Versions: []domain.AttachmentVersion{
				{Version: "v1", SHA256: "seed-policy-v1", UploadedAt: baseTime, Superseded: false},
			}},
			{ID: "att-log", Name: "审计日志样本.csv", Versions: []domain.AttachmentVersion{
				{Version: "v1", SHA256: "seed-log-v1", UploadedAt: baseTime, Superseded: false},
			}},
			{ID: "att-backup", Name: "备份配置说明.docx", Versions: []domain.AttachmentVersion{
				{Version: "v1", SHA256: "seed-backup-v1", UploadedAt: baseTime, Superseded: false},
			}},
		},
		Evidence: []domain.EvidenceRef{
			{
				ID: "ev-1", MetricID: "m-access", ClaimID: "c-access-1",
				Kind: domain.EvidenceSection, SectionID: "s-3-2",
				SectionRelation: "章节 3.2 第 2 段的角色矩阵与指标 m-access 对应",
			},
			{
				ID: "ev-2", MetricID: "m-access", ClaimID: "c-access-1",
				Kind: domain.EvidenceAttachment, AttachmentID: "att-policy", Version: "v1",
				SectionRelation: "附件 att-policy v1 第 1 节权限清单补充支撑同一主张，与章节 3.2 分别说明",
			},
			{
				ID: "ev-3", MetricID: "m-audit", ClaimID: "c-audit-1",
				Kind: domain.EvidenceSection, SectionID: "s-4-1",
				SectionRelation: "章节 4.1 描述审计日志采集范围，对应指标 m-audit",
			},
			{
				ID: "ev-4", MetricID: "m-audit", ClaimID: "c-audit-2",
				Kind: domain.EvidenceAttachment, AttachmentID: "att-log", Version: "v1",
				SectionRelation: "附件 att-log v1 留存周期字段支撑保留期主张",
			},
			{
				ID: "ev-5", MetricID: "m-backup", ClaimID: "c-backup-1",
				Kind: domain.EvidenceAttachment, AttachmentID: "att-backup", Version: "v1",
				SectionRelation: "附件 att-backup v1 备份窗口章节支撑每日备份主张",
			},
		},
		SignOffs: []domain.SignOff{
			{
				ID: "signoff-m-access-seed", MetricID: "m-access", Owner: "张敏",
				Decision: "approved", Reason: "章节与附件双重证据核对无误",
				BasisRefs: []string{"ev-1", "ev-2"}, CreatedAt: baseTime.Add(2 * time.Hour), Confirmed: true,
			},
			{
				ID: "signoff-m-backup-draft", MetricID: "m-backup", Owner: "王芳",
				Decision: "approved", Reason: "待恢复演练复核后确认",
				BasisRefs: []string{"ev-5"}, CreatedAt: baseTime.Add(3 * time.Hour), Confirmed: false,
			},
		},
	}
}

// Write 把种子台账、签核依据文件与首版附件清单写入数据目录。
func Write(dataStore *store.Store, manifestReason string) error {
	registry := Registry()
	if err := dataStore.SaveRegistry(registry); err != nil {
		return err
	}
	for _, signOff := range registry.SignOffs {
		record := store.SignOffRecord{
			ID: signOff.ID, MetricID: signOff.MetricID, Owner: signOff.Owner,
			Decision: signOff.Decision, Reason: signOff.Reason, BasisRefs: signOff.BasisRefs,
			Confirmed: signOff.Confirmed, CreatedAt: signOff.CreatedAt,
		}
		if err := dataStore.SaveSignOff(record); err != nil {
			return err
		}
	}
	return nil
}
