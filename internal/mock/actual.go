package mock

import (
	"math"
	"time"
)

// BaselineMW 是无冲击时的典型负荷基准。
const BaselineMW = 500.0

// baselineAt 计算某时刻的历史基线（日内节律），单看它无法反映突发冲击。
func baselineAt(at time.Time) float64 {
	idx := int(at.Unix() / int64(time.Hour))
	return BaselineMW + 40*math.Sin(float64(idx)*math.Pi/6)
}

// ActualAt 计算某时刻叠加冲击后的"实际"负荷，噪声由时刻确定性生成。
func ActualAt(at time.Time, shocks []LoadShock) float64 {
	idx := int(at.Unix() / int64(time.Hour))
	delta := 0.0
	noise := 0.0
	for _, sh := range shocks {
		if sh.Affects(at) {
			delta += sh.DeltaMW
			noise += deterministicNoise(idx, sh.NoiseMW)
		}
	}
	return round2(baselineAt(at) + delta + noise)
}

// BaselineSeries 生成 [start, start+hours) 的逐小时基线曲线点。
func BaselineSeries(start time.Time, hours int) []float64 {
	out := make([]float64, 0, hours)
	for i := 0; i < hours; i++ {
		out = append(out, round2(baselineAt(start.Add(time.Duration(i)*time.Hour))))
	}
	return out
}

// deterministicNoise 基于整点序号生成 [-amp, amp] 的确定性扰动。
func deterministicNoise(idx int, amp float64) float64 {
	x := math.Sin(float64(idx)*12.9898) * 43758.5453
	frac := x - math.Floor(x)
	return (frac*2 - 1) * amp
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
