package forecast

import (
	"context"
	"fmt"

	"loadforecast/internal/domain"
)

// ApproveAdjustment 人工调整预测区间并锁定曲线。
// 调整前区间随审批记录保留，锁定版本继承父版本的全部曲线点。
func (e *Engine) ApproveAdjustment(
	ctx context.Context,
	curveID string,
	newInterval domain.Interval,
	approver string,
	reason string,
) (domain.ForecastVersion, domain.ApprovalRecord, error) {
	if !newInterval.Valid() {
		return domain.ForecastVersion{}, domain.ApprovalRecord{},
			fmt.Errorf("forecast: invalid interval %s", newInterval)
	}
	parent, err := e.ensureCurve(ctx, curveID)
	if err != nil {
		return domain.ForecastVersion{}, domain.ApprovalRecord{}, err
	}

	note := fmt.Sprintf(
		"人工审批：继承版本 v%d 的曲线点，区间由 %s 调整为 %s 并锁定；审批理由：%s",
		parent.Version, parent.Interval, newInterval, reason)

	version := domain.ForecastVersion{
		CurveID:       curveID,
		Source:        domain.SourceApproval,
		Interval:      newInterval,
		Points:        append([]domain.Point(nil), parent.Points...),
		Locked:        true,
		ParentVersion: parent.Version,
		LineageNote:   note,
		ShockIDs:      append([]string(nil), parent.ShockIDs...),
		CreatedAt:     e.now(),
	}
	lineage := domain.LineageEntry{
		ParentVersion: parent.Version,
		CurveID:       curveID,
		Source:        domain.SourceApproval,
		Note:          note,
		At:            e.now(),
	}
	if err := e.store.Commit(ctx, version, lineage); err != nil {
		return domain.ForecastVersion{}, domain.ApprovalRecord{}, err
	}
	saved, err := e.store.LatestVersion(ctx, curveID)
	if err != nil {
		return domain.ForecastVersion{}, domain.ApprovalRecord{}, err
	}

	rec := domain.ApprovalRecord{
		ID:              e.store.NextID("apr"),
		CurveID:         curveID,
		ApprovedVersion: saved.Version,
		BeforeInterval:  parent.Interval,
		AfterInterval:   newInterval,
		Reason:          reason,
		Approver:        approver,
		Revoked:         false,
		CreatedAt:       e.now(),
	}
	if err := e.store.AppendApproval(ctx, rec); err != nil {
		return domain.ForecastVersion{}, domain.ApprovalRecord{}, err
	}
	return saved, rec, nil
}

// ActiveApproval 返回曲线最新且尚未撤销的审批记录，没有则返回 false。
func (e *Engine) ActiveApproval(ctx context.Context, curveID string) (domain.ApprovalRecord, bool) {
	recs := e.store.ApprovalsOf(ctx, curveID)
	for i := len(recs) - 1; i >= 0; i-- {
		if !recs[i].Revoked {
			return recs[i], true
		}
	}
	return domain.ApprovalRecord{}, false
}
