package forecast

import (
	"math"
	"time"

	"loadforecast/internal/domain"
	"loadforecast/internal/mock"
)

// BaselineCurve 生成 [start, start+hours) 内逐小时的历史基线曲线。
// 仅由固定日内节律构成，单看历史曲线无法反映突发冲击。
func BaselineCurve(start time.Time, hours int) []domain.Point {
	points := make([]domain.Point, 0, hours)
	series := mock.BaselineSeries(start, hours)
	for i, value := range series {
		at := start.Add(time.Duration(i) * time.Hour)
		points = append(points, domain.Point{At: at, Value: value})
	}
	return points
}

// BaselineInterval 给出基线预测区间，宽度随基准负荷比例设定。
func BaselineInterval() domain.Interval {
	return domain.Interval{
		Lower: round2(mock.BaselineMW * 0.92),
		Upper: round2(mock.BaselineMW * 1.08),
	}
}

// ActualAt 计算某时刻叠加冲击后的"实际"负荷，噪声由时刻确定性生成。
func ActualAt(at time.Time, shocks []mock.LoadShock) float64 {
	return mock.ActualAt(at, shocks)
}

// IntervalFor 依据曲线均值重算区间：均值 ±8%，下限不低于 0。
func IntervalFor(points []domain.Point) domain.Interval {
	if len(points) == 0 {
		return domain.Interval{}
	}
	sum := 0.0
	for _, p := range points {
		sum += p.Value
	}
	mean := sum / float64(len(points))
	lower := math.Max(0, mean*0.92)
	upper := mean * 1.08
	return domain.Interval{Lower: round2(lower), Upper: round2(upper)}
}

// ScaleInterval 按比例整体平移并伸缩人工区间，供审批调整使用。
func ScaleInterval(in domain.Interval, factor float64) domain.Interval {
	mid := (in.Lower + in.Upper) / 2
	half := (in.Upper - in.Lower) / 2 * factor
	lower := math.Max(0, mid-half)
	return domain.Interval{Lower: round2(lower), Upper: round2(mid + half)}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
