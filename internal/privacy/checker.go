package privacy

import (
	"fmt"

	"synthgov/internal/datagen"
)

// Thresholds 控制三项检查的放行阈值。
type Thresholds struct {
	MaxCategoryTVD float64
	MaxCityTVD     float64
	MaxAgeMeanDiff float64
	NearDupHamming int
}

// DefaultThresholds 与 NearDupThreshold 保持一致的默认配置。
func DefaultThresholds() Thresholds {
	return Thresholds{
		MaxCategoryTVD: 0.25,
		MaxCityTVD:     0.35,
		MaxAgeMeanDiff: 12,
		NearDupHamming: NearDupThreshold,
	}
}

// DuplicateMatch 描述一条合成记录与真实样本的重复关系。
type DuplicateMatch struct {
	SyntheticID string `json:"syntheticId"`
	RealID      string `json:"realId"`
	Kind        string `json:"kind"`
	Hamming     int    `json:"hamming,omitempty"`
	DerivedFrom string `json:"derivedFrom,omitempty"`
}

// Finding 是检查中发现的单个问题。
type Finding struct {
	Severity string `json:"severity"`
	Check    string `json:"check"`
	Message  string `json:"message"`
}

// Report 是三项联合检查的完整结果。
type Report struct {
	BatchID      string             `json:"batchId"`
	Passed       bool               `json:"passed"`
	Distribution DistributionReport `json:"distribution"`
	Duplicates   []DuplicateMatch   `json:"duplicates"`
	Sensitive    []SensitiveHit     `json:"sensitive"`
	Findings     []Finding          `json:"findings"`
}

// CheckBatch 对候选批次执行生成分布、重复指纹、敏感模式三项联合检查。
func CheckBatch(real []datagen.Record, b datagen.Batch, th Thresholds) Report {
	rep := Report{
		BatchID:      b.ID,
		Distribution: CheckDistribution(real, b),
		Duplicates:   []DuplicateMatch{},
		Sensitive:    []SensitiveHit{},
		Findings:     []Finding{},
	}
	rep.Duplicates = findDuplicates(real, b, th)
	rep.Sensitive = ScanSensitive(b)
	if rep.Duplicates == nil {
		rep.Duplicates = []DuplicateMatch{}
	}
	if rep.Sensitive == nil {
		rep.Sensitive = []SensitiveHit{}
	}
	rep.evaluate(th)
	return rep
}

func findDuplicates(real []datagen.Record, b datagen.Batch, th Thresholds) []DuplicateMatch {
	realExact := map[string]datagen.Record{}
	realSim := make([]struct {
		rec datagen.Record
		fp  uint64
	}, 0, len(real))
	for _, r := range real {
		realExact[ExactFingerprint(r)] = r
		realSim = append(realSim, struct {
			rec datagen.Record
			fp  uint64
		}{r, SimHash(r)})
	}
	var matches []DuplicateMatch
	for _, s := range b.Records {
		if r, ok := realExact[ExactFingerprint(s)]; ok {
			matches = append(matches, DuplicateMatch{
				SyntheticID: s.ID, RealID: r.ID, Kind: "exact",
				DerivedFrom: s.DerivedFrom,
			})
			continue
		}
		sfp := SimHash(s)
		best := -1
		bestDist := 65
		for i, rs := range realSim {
			if d := HammingDistance(sfp, rs.fp); d < bestDist {
				bestDist, best = d, i
			}
		}
		if best >= 0 && bestDist <= th.NearDupHamming {
			matches = append(matches, DuplicateMatch{
				SyntheticID: s.ID, RealID: realSim[best].rec.ID,
				Kind: "near-duplicate", Hamming: bestDist,
				DerivedFrom: s.DerivedFrom,
			})
		}
	}
	return matches
}

func (r *Report) evaluate(th Thresholds) {
	d := r.Distribution
	if d.CategoryTVD > th.MaxCategoryTVD {
		r.Findings = append(r.Findings, Finding{"high", "distribution",
			fmt.Sprintf("类别分布 TVD=%.3f 超过阈值 %.2f", d.CategoryTVD, th.MaxCategoryTVD)})
	}
	if d.CityTVD > th.MaxCityTVD {
		r.Findings = append(r.Findings, Finding{"medium", "distribution",
			fmt.Sprintf("城市分布 TVD=%.3f 超过阈值 %.2f", d.CityTVD, th.MaxCityTVD)})
	}
	if d.AgeMeanDelta > th.MaxAgeMeanDiff {
		r.Findings = append(r.Findings, Finding{"medium", "distribution",
			fmt.Sprintf("年龄均值偏差 %.2f 超过阈值 %.2f", d.AgeMeanDelta, th.MaxAgeMeanDiff)})
	}
	for _, m := range r.Duplicates {
		sev := "high"
		if m.Kind == "near-duplicate" {
			sev = "medium"
		}
		r.Findings = append(r.Findings, Finding{sev, "duplicate-fingerprint",
			fmt.Sprintf("合成记录 %s 与真实样本 %s 命中 %s（汉明距离=%d）",
				m.SyntheticID, m.RealID, m.Kind, m.Hamming)})
	}
	for _, h := range r.Sensitive {
		r.Findings = append(r.Findings, Finding{"high", "sensitive-pattern",
			fmt.Sprintf("记录 %s 字段 %s 命中 %s: %s", h.RecordID, h.Field, h.Kind, h.Value)})
	}
	if r.Findings == nil {
		r.Findings = []Finding{}
	}
	r.Passed = len(r.Findings) == 0
}
