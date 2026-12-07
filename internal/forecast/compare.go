package forecast

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"loadforecast/internal/domain"
)

// PointDeviation 是单个时点的假设与实际偏差。
type PointDeviation struct {
	At         time.Time `json:"at"`
	Hypothesis float64   `json:"hypothesis"`
	Actual     float64   `json:"actual"`
	Diff       float64   `json:"diff"`
	AbsDiff    float64   `json:"absDiff"`
	WithinBand bool      `json:"withinBand"`
	ShockID    string    `json:"shockId,omitempty"`
}

// DeviationReport 比较一个预测版本（假设）与实际观测。
type DeviationReport struct {
	CurveID        string               `json:"curveId"`
	Version        int64                `json:"version"`
	Source         domain.VersionSource `json:"source"`
	Interval       domain.Interval      `json:"interval"`
	ComparedPoints int                  `json:"comparedPoints"`
	MAE            float64              `json:"mae"`
	MaxAbsDiff     float64              `json:"maxAbsDiff"`
	BandBreaches   int                  `json:"bandBreaches"`
	Points         []PointDeviation     `json:"points"`
}

// CompareVersion 用已入库观测对比指定预测版本，量化假设与实际的差距。
func (e *Engine) CompareVersion(
	ctx context.Context,
	version int64,
) (DeviationReport, error) {
	hyp, err := e.store.Version(ctx, version)
	if err != nil {
		return DeviationReport{}, fmt.Errorf("forecast: %w", err)
	}
	actualByHour := map[time.Time]float64{}
	cnt := map[time.Time]int{}
	sum := map[time.Time]float64{}
	for _, o := range e.store.Observations(ctx) {
		key := o.At.Truncate(time.Hour)
		cnt[key]++
		sum[key] += o.ActualMW
	}
	for key, n := range cnt {
		actualByHour[key] = round2(sum[key] / float64(n))
	}

	report := DeviationReport{
		CurveID:  hyp.CurveID,
		Version:  hyp.Version,
		Source:   hyp.Source,
		Interval: hyp.Interval,
	}
	totalAbs := 0.0
	for _, p := range hyp.Points {
		actual, ok := actualByHour[p.At.Truncate(time.Hour)]
		if !ok {
			continue
		}
		diff := round2(p.Value - actual)
		dev := PointDeviation{
			At:         p.At,
			Hypothesis: p.Value,
			Actual:     actual,
			Diff:       diff,
			AbsDiff:    round2(math.Abs(diff)),
			WithinBand: actual >= hyp.Interval.Lower && actual <= hyp.Interval.Upper,
		}
		for _, sh := range e.shocks {
			if sh.Affects(p.At) {
				dev.ShockID = sh.ID
				break
			}
		}
		if !dev.WithinBand {
			report.BandBreaches++
		}
		totalAbs += dev.AbsDiff
		if dev.AbsDiff > report.MaxAbsDiff {
			report.MaxAbsDiff = dev.AbsDiff
		}
		report.Points = append(report.Points, dev)
	}
	if report.ComparedPoints = len(report.Points); report.ComparedPoints > 0 {
		report.MAE = round2(totalAbs / float64(report.ComparedPoints))
	}
	sort.Slice(report.Points, func(i, j int) bool {
		return report.Points[i].At.Before(report.Points[j].At)
	})
	return report, nil
}
