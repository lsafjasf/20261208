package privacy

import (
	"math"

	"synthgov/internal/datagen"
)

// TVD 计算两个离散概率分布的总变差距离，取值范围 [0,1]。
func TVD(a, b map[string]float64) float64 {
	keys := map[string]struct{}{}
	for k := range a {
		keys[k] = struct{}{}
	}
	for k := range b {
		keys[k] = struct{}{}
	}
	var sum float64
	for k := range keys {
		sum += math.Abs(a[k] - b[k])
	}
	return sum / 2
}

func empirical(recs []datagen.Record, pick func(datagen.Record) string) map[string]float64 {
	counts := map[string]int{}
	for _, r := range recs {
		counts[pick(r)]++
	}
	out := make(map[string]float64, len(counts))
	for k, c := range counts {
		out[k] = float64(c) / float64(len(recs))
	}
	return out
}

// NumericStats 描述一个数值字段的均值与标准差。
type NumericStats struct {
	Mean   float64 `json:"mean"`
	StdDev float64 `json:"stdDev"`
}

func ageStats(recs []datagen.Record) NumericStats {
	var sum float64
	for _, r := range recs {
		sum += float64(r.Age)
	}
	mean := sum / float64(len(recs))
	var sq float64
	for _, r := range recs {
		d := float64(r.Age) - mean
		sq += d * d
	}
	return NumericStats{Mean: mean, StdDev: math.Sqrt(sq / float64(len(recs)))}
}

// DistributionReport 汇总合成批次相对真实样本的分布偏差。
type DistributionReport struct {
	CategoryTVD    float64      `json:"categoryTvd"`
	CityTVD        float64      `json:"cityTvd"`
	RealAge        NumericStats `json:"realAge"`
	SyntheticAge   NumericStats `json:"syntheticAge"`
	AgeMeanDelta   float64      `json:"ageMeanDelta"`
	AgeStdDevDelta float64      `json:"ageStdDevDelta"`
}

// CheckDistribution 计算类别/城市 TVD 与年龄统计差异。
func CheckDistribution(real []datagen.Record, b datagen.Batch) DistributionReport {
	realCat := empirical(real, func(r datagen.Record) string { return r.Category })
	synCat := empirical(b.Records, func(r datagen.Record) string { return r.Category })
	realCity := empirical(real, func(r datagen.Record) string { return r.City })
	synCity := empirical(b.Records, func(r datagen.Record) string { return r.City })
	ra, sa := ageStats(real), ageStats(b.Records)
	return DistributionReport{
		CategoryTVD:    TVD(realCat, synCat),
		CityTVD:        TVD(realCity, synCity),
		RealAge:        ra,
		SyntheticAge:   sa,
		AgeMeanDelta:   math.Abs(ra.Mean - sa.Mean),
		AgeStdDevDelta: math.Abs(ra.StdDev - sa.StdDev),
	}
}
