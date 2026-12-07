package rank

import (
	"fmt"
	"math"
	"sort"

	"summaryrank/internal/model"
)

// Signals 是指标的相对变化信号。
type Signals struct {
	Delta     float64 `json:"delta"`
	RelChange float64 `json:"relChange"`
	Magnitude float64 `json:"magnitude"`
	Direction string  `json:"direction"`
}

// Factors 是三个归一化因子。
type Factors struct {
	Change   float64 `json:"change"`
	Sample   float64 `json:"sample"`
	Evidence float64 `json:"evidence"`
}

// Item 是单个指标的完整排序结果与理由。
type Item struct {
	MetricID        string   `json:"metricId"`
	Name            string   `json:"name"`
	Included        bool     `json:"included"`
	Score           float64  `json:"score,omitempty"`
	Factors         *Factors `json:"factors,omitempty"`
	Signals         *Signals `json:"signals,omitempty"`
	SampleSize      int      `json:"sampleSize,omitempty"`
	EvidenceVersion int      `json:"evidenceVersion,omitempty"`
	EvidenceStatus  string   `json:"evidenceStatus,omitempty"`
	Rank            int      `json:"rank,omitempty"`
	IncludeReasons  []string `json:"includeReasons,omitempty"`
	ExcludeReasons  []string `json:"excludeReasons,omitempty"`
}

// Ranking 是一轮的指标排序结果。
type Ranking struct {
	ID       string        `json:"profileId"`
	Weights  model.Weights `json:"weights"`
	Scales   model.Scales  `json:"scales"`
	Items    []Item        `json:"items"`
	Included []Item        `json:"included"`
	Excluded []Item        `json:"excluded"`
}

func pct(x float64) string {
	return fmt.Sprintf("%.1f%%", x*100)
}

func factorPct(x float64) string {
	return fmt.Sprintf("%.2f", x)
}

// signals 计算相对变化与方向。
func signals(m model.Metric) Signals {
	delta := m.Value - m.Baseline
	rel := 0.0
	if m.Baseline != 0 {
		rel = delta / m.Baseline
	}
	direction := "up"
	if delta < 0 {
		direction = "down"
	}
	return Signals{
		Delta:     delta,
		RelChange: rel,
		Magnitude: math.Abs(rel),
		Direction: direction,
	}
}

// changeFactor 以 changeRef（默认 50%）为满刻度线性截断。
func changeFactor(magnitude, ref float64) float64 {
	f := magnitude / ref
	if f > 1 {
		f = 1
	}
	return f
}

// sampleFactor 以 log10 饱和：log10(n+1)/log10(sampleRef+1)，封顶 1。
// 分子分母统一 +1，使最小样本（n 接近 0）时因子也从 0 平滑起步。
func sampleFactor(n int, ref float64) float64 {
	f := math.Log10(float64(n)+1) / math.Log10(ref+1)
	if f > 1 {
		f = 1
	}
	return f
}

// evidenceFactor 按版本序数打分，封顶 1；deprecated 由闸门排除。
func evidenceFactor(version int, ref int) float64 {
	f := float64(version) / float64(ref)
	if f > 1 {
		f = 1
	}
	return f
}

// evaluate 计算单指标的因子、闸门与理由。
func evaluate(m model.Metric, w model.Weights, s model.Scales) Item {
	item := Item{
		MetricID:        m.ID,
		Name:            m.Name,
		SampleSize:      m.SampleSize,
		EvidenceVersion: m.Evidence.Version,
		EvidenceStatus:  m.Evidence.Status,
	}
	sig := signals(m)
	item.Signals = &sig

	var excludes []string
	if m.SampleSize < s.MinSampleSize {
		excludes = append(excludes, fmt.Sprintf(
			"sample_below_min: 样本量 %d < 最低要求 %d，小样本幅度不可信",
			m.SampleSize, s.MinSampleSize))
	}
	deprecated := m.Evidence.Status == "deprecated"
	if deprecated {
		excludes = append(excludes, fmt.Sprintf(
			"evidence_deprecated: 证据版本 v%d 状态为 deprecated（口径已废止）",
			m.Evidence.Version))
	}
	// 已废止口径不再叠加版本过旧理由；其余低版本证据给出版本与临时两条说明。
	if !deprecated && m.Evidence.Version < s.MinEvidenceVersion {
		excludes = append(excludes, fmt.Sprintf(
			"evidence_version_stale: 临时证据 v%d 低于最低版本 v%d",
			m.Evidence.Version, s.MinEvidenceVersion))
		excludes = append(excludes, fmt.Sprintf(
			"evidence_version_stale: 证据版本 v%d < 最低版本 v%d",
			m.Evidence.Version, s.MinEvidenceVersion))
	}
	if len(excludes) > 0 {
		item.Included = false
		item.ExcludeReasons = excludes
		return item
	}

	cf := changeFactor(sig.Magnitude, s.ChangeRef)
	sf := sampleFactor(m.SampleSize, s.SampleRef)
	ef := evidenceFactor(m.Evidence.Version, s.EvidenceVersionRef)
	item.Factors = &Factors{Change: cf, Sample: sf, Evidence: ef}
	item.Score = w.Change*cf + w.Sample*sf + w.Evidence*ef
	item.Included = true
	item.IncludeReasons = []string{
		fmt.Sprintf("change_signal: %s 相对变化 %s（幅度因子 %s，刻度 %.0f%%）",
			sig.Direction, withSign(pct(sig.RelChange)), factorPct(cf), s.ChangeRef*100),
		fmt.Sprintf("sample_ok: 样本量 %d ≥ %d（置信因子 %s，log 饱和刻度 %.0f）",
			m.SampleSize, s.MinSampleSize, factorPct(sf), s.SampleRef),
		fmt.Sprintf("evidence_ok: 证据 v%d/%s 已核验（版本因子 %s，参考版本 v%d）",
			m.Evidence.Version, m.Evidence.Status, factorPct(ef), s.EvidenceVersionRef),
	}
	return item
}

func withSign(p string) string {
	if len(p) > 0 && p[0] != '-' {
		return "+" + p
	}
	return p
}

// Run 对整批指标执行闸门与多因子排序。
func Run(profileID string, w model.Weights, s model.Scales, metrics []model.Metric) Ranking {
	r := Ranking{
		ID:       profileID,
		Weights:  w,
		Scales:   s,
		Items:    []Item{},
		Included: []Item{},
		Excluded: []Item{},
	}
	for _, m := range metrics {
		r.Items = append(r.Items, evaluate(m, w, s))
	}
	for _, it := range r.Items {
		if it.Included {
			r.Included = append(r.Included, it)
		} else {
			r.Excluded = append(r.Excluded, it)
		}
	}
	sort.SliceStable(r.Included, func(i, j int) bool {
		return r.Included[i].Score > r.Included[j].Score
	})
	for i := range r.Included {
		r.Included[i].Rank = i + 1
	}
	return r
}

// ScoreOf 在已完成的排序中按指标 ID 取综合分。
func (r Ranking) ScoreOf(metricID string) (float64, bool) {
	for _, it := range r.Items {
		if it.MetricID == metricID {
			return it.Score, it.Included
		}
	}
	return 0, false
}
