package forecast

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"loadforecast/internal/domain"
)

// IngestResult 描述一次观测摄取后的处理结果。
type IngestResult struct {
	Observation    domain.Observation
	Updated        bool
	NewVersion     int64
	Reason         string
	AffectedPoints int
}

// IngestObservation 落盘一条新观测；曲线未锁定时立即重算，锁定时只留观测。
func (e *Engine) IngestObservation(
	ctx context.Context,
	curveID string,
	obs domain.Observation,
) (IngestResult, error) {
	latest, err := e.ensureCurve(ctx, curveID)
	if err != nil {
		return IngestResult{}, err
	}
	if obs.ID == "" {
		return IngestResult{}, fmt.Errorf("forecast: observation id is required")
	}
	if obs.CreatedAt.IsZero() {
		obs.CreatedAt = e.now()
	}
	if err := e.store.AppendObservation(ctx, obs); err != nil {
		return IngestResult{}, err
	}

	result := IngestResult{Observation: obs, Reason: "观测已记录"}
	if latest.Locked {
		result.Reason = fmt.Sprintf(
			"曲线已锁定于版本 v%d，新观测只入库，不改变锁定预测", latest.Version)
		return result, nil
	}

	newVersion, affected, note, err := e.recompute(ctx, latest, obs)
	if err != nil {
		return IngestResult{}, err
	}
	result.Updated = true
	result.NewVersion = newVersion
	result.AffectedPoints = affected
	result.Reason = note
	return result, nil
}

// recompute 用全部已入库观测重算未锁定曲线，生成继承版本。
func (e *Engine) recompute(
	ctx context.Context,
	parent domain.ForecastVersion,
	trigger domain.Observation,
) (newVersion int64, affected int, note string, err error) {
	all := e.store.Observations(ctx)
	// 按整点聚合观测均值。
	buckets := map[time.Time][]float64{}
	for _, o := range all {
		key := o.At.Truncate(time.Hour)
		buckets[key] = append(buckets[key], o.ActualMW)
	}

	points := make([]domain.Point, len(parent.Points))
	copy(points, parent.Points)
	hitShocks := map[string]bool{}
	for i, p := range points {
		key := p.At.Truncate(time.Hour)
		if vals, ok := buckets[key]; ok {
			sum := 0.0
			for _, v := range vals {
				sum += v
			}
			points[i].Value = round2(sum / float64(len(vals)))
			affected++
			for _, sh := range e.shocks {
				if sh.Affects(p.At) {
					hitShocks[sh.ID] = true
				}
			}
		}
	}

	ids := make([]string, 0, len(hitShocks))
	for id := range hitShocks {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	note = fmt.Sprintf(
		"观测更新：继承版本 v%d 的曲线结构，吸收观测 %s 后重算 %d 个时点，其余时点保持继承值；关联冲击 [%s]",
		parent.Version, trigger.ID, affected, strings.Join(ids, ", "))

	version := domain.ForecastVersion{
		CurveID:       parent.CurveID,
		Source:        domain.SourceObservation,
		Interval:      IntervalFor(points),
		Points:        points,
		Locked:        false,
		ParentVersion: parent.Version,
		LineageNote:   note,
		ShockIDs:      ids,
		CreatedAt:     e.now(),
	}
	lineage := domain.LineageEntry{
		ParentVersion: parent.Version,
		CurveID:       parent.CurveID,
		Source:        domain.SourceObservation,
		Note:          note,
		At:            e.now(),
	}
	if err := e.store.Commit(ctx, version, lineage); err != nil {
		return 0, 0, "", err
	}
	saved, err := e.store.LatestVersion(ctx, parent.CurveID)
	if err != nil {
		return 0, 0, "", err
	}
	return saved.Version, affected, note, nil
}
