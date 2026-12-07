package forecast

import (
	"context"
	"fmt"

	"loadforecast/internal/domain"
)

// RevokeApproval 撤销一条生效中的审批。
// 撤销不会删除历史：在审批锁定版本之后追加一个新的锁定版本，
// 区间恢复到该次审批之前的区间，审批记录写入撤销留痕。
func (e *Engine) RevokeApproval(
	ctx context.Context,
	approvalID string,
	operator string,
	note string,
) (domain.ForecastVersion, domain.ApprovalRecord, error) {
	var target domain.ApprovalRecord
	found := false
	for _, rec := range e.store.AllApprovals(ctx) {
		if rec.ID == approvalID {
			target = rec
			found = true
			break
		}
	}
	if !found {
		return domain.ForecastVersion{}, domain.ApprovalRecord{},
			fmt.Errorf("forecast: approval %s not found", approvalID)
	}
	if target.Revoked {
		return domain.ForecastVersion{}, domain.ApprovalRecord{},
			fmt.Errorf("forecast: approval %s already revoked", approvalID)
	}

	locked, err := e.store.Version(ctx, target.ApprovedVersion)
	if err != nil {
		return domain.ForecastVersion{}, domain.ApprovalRecord{}, err
	}

	lineageNote := fmt.Sprintf(
		"撤销审批 %s：在锁定版本 v%d 之后保留新的锁定版本，区间由 %s 恢复为审批前 %s；操作人 %s；说明：%s",
		approvalID, locked.Version, target.AfterInterval, target.BeforeInterval, operator, note)

	version := domain.ForecastVersion{
		CurveID:       target.CurveID,
		Source:        domain.SourceRevocation,
		Interval:      target.BeforeInterval,
		Points:        append([]domain.Point(nil), locked.Points...),
		Locked:        true,
		ParentVersion: locked.Version,
		LineageNote:   lineageNote,
		ShockIDs:      append([]string(nil), locked.ShockIDs...),
		CreatedAt:     e.now(),
	}
	lineage := domain.LineageEntry{
		ParentVersion: locked.Version,
		CurveID:       target.CurveID,
		Source:        domain.SourceRevocation,
		Note:          lineageNote,
		At:            e.now(),
	}
	if err := e.store.Commit(ctx, version, lineage); err != nil {
		return domain.ForecastVersion{}, domain.ApprovalRecord{}, err
	}
	saved, err := e.store.LatestVersion(ctx, target.CurveID)
	if err != nil {
		return domain.ForecastVersion{}, domain.ApprovalRecord{}, err
	}
	if err := e.store.MarkApprovalRevoked(
		ctx, approvalID, saved.Version, note, e.now()); err != nil {
		return domain.ForecastVersion{}, domain.ApprovalRecord{}, err
	}

	updated := target
	updated.Revoked = true
	updated.RevokeVersion = saved.Version
	updated.RevokeNote = note
	return saved, updated, nil
}
