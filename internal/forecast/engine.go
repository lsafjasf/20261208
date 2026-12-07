package forecast

import (
	"context"
	"fmt"
	"time"

	"loadforecast/internal/domain"
	"loadforecast/internal/mock"
	"loadforecast/internal/store"
)

// Engine 编排预测版本、观测更新与人工审批流程。
type Engine struct {
	store  *store.Store
	shocks []mock.LoadShock
	now    func() time.Time
}

// NewEngine 注入存储与 mock 冲击源。
func NewEngine(st *store.Store, shocks []mock.LoadShock) *Engine {
	return &Engine{store: st, shocks: shocks, now: time.Now}
}

// WithClock 替换时钟，便于测试构造确定性时间。
func (e *Engine) WithClock(clock func() time.Time) *Engine {
	e.now = clock
	return e
}

// shocksOn 返回某曲线版本涉及的冲击 ID 列表（去重保序）。
func shockIDs(points []domain.Point, shocks []mock.LoadShock) []string {
	seen := map[string]bool{}
	var ids []string
	for _, p := range points {
		for _, sh := range shocks {
			if sh.Affects(p.At) && !seen[sh.ID] {
				seen[sh.ID] = true
				ids = append(ids, sh.ID)
			}
		}
	}
	return ids
}

// CreateBaseline 基于历史曲线建立未锁定的基线预测版本。
func (e *Engine) CreateBaseline(ctx context.Context, curveID string, hours int) (domain.ForecastVersion, error) {
	base := e.now().Truncate(time.Hour)
	points := BaselineCurve(base, hours)
	version := domain.ForecastVersion{
		CurveID:       curveID,
		Source:        domain.SourceBaseline,
		Interval:      BaselineInterval(),
		Points:        points,
		Locked:        false,
		ParentVersion: 0,
		LineageNote:   "基线版本：仅依据历史曲线与日内节律生成，未考虑外部冲击",
		ShockIDs:      shockIDs(points, e.shocks),
		CreatedAt:     e.now(),
	}
	lineage := domain.LineageEntry{
		ParentVersion: 0,
		CurveID:       curveID,
		Source:        domain.SourceBaseline,
		Note:          version.LineageNote,
		At:            e.now(),
	}
	if err := e.store.Commit(ctx, version, lineage); err != nil {
		return domain.ForecastVersion{}, err
	}
	return e.store.LatestVersion(ctx, curveID)
}

// Latest 读取曲线最新版本。
func (e *Engine) Latest(ctx context.Context, curveID string) (domain.ForecastVersion, error) {
	return e.store.LatestVersion(ctx, curveID)
}

// ensureCurve 校验曲线存在并返回最新版本。
func (e *Engine) ensureCurve(ctx context.Context, curveID string) (domain.ForecastVersion, error) {
	latest, err := e.store.LatestVersion(ctx, curveID)
	if err != nil {
		return domain.ForecastVersion{}, fmt.Errorf("forecast: %w", err)
	}
	return latest, nil
}
