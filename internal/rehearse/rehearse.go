package rehearse

import (
	"fmt"

	"summaryrank/internal/model"
	"summaryrank/internal/rank"
	"summaryrank/internal/weights"
)

// Candidate 描述一个待演练的候选排序原因。
type Candidate struct {
	CandidateID string
	Cause       string
	Basis       string
	Raw         model.RawWeights
	Recommended bool
}

// CandidateResult 是单个候选在 mock 集上的演练结果。
type CandidateResult struct {
	CandidateID         string            `json:"candidateId"`
	Cause               string            `json:"cause"`
	Basis               string            `json:"basis"`
	RawWeights          model.RawWeights  `json:"rawWeights"`
	Weights             model.Weights     `json:"weights"`
	Order               []string          `json:"order"`
	Names               map[string]string `json:"names"`
	Top3                []string          `json:"top3"`
	Excluded            []string          `json:"excluded"`
	RankDeltaVsBaseline map[string]int    `json:"rankDeltaVsBaseline"`
	Notes               []string          `json:"notes"`
	Recommended         bool              `json:"recommended"`
}

// Report 是本地 mock 演练报告。
type Report struct {
	SchemaVersion  string            `json:"schemaVersion"`
	RanAt          string            `json:"ranAt"`
	Scales         model.Scales      `json:"scales"`
	Baseline       CandidateResult   `json:"baseline"`
	Candidates     []CandidateResult `json:"candidates"`
	RecommendedID  string            `json:"recommendedId"`
	Recommendation string            `json:"recommendation"`
}

// DefaultCandidates 返回三个候选原因及朴素基线。
func DefaultCandidates() []Candidate {
	return []Candidate{
		{
			CandidateID: "cand_change_first",
			Cause:       "候选原因 A：管理层直觉——变化幅度越大的指标越应排在摘要前头",
			Basis:       "原始权重 8/1/1，近似只按相对变化幅度排序；用于暴露小样本与旧证据噪声。",
			Raw:         model.RawWeights{Change: 8, Sample: 1, Evidence: 1},
		},
		{
			CandidateID: "cand_balanced",
			Cause:       "候选原因 B：幅度、样本量、证据版本同量级进入排序，小样本高波动不得靠幅度登顶",
			Basis:       "原始权重 4/3/3（归一化 0.40/0.30/0.30）；样本量 log 饱和、证据按版本序数打分，并保留纳入/排除闸门。",
			Raw:         model.RawWeights{Change: 4, Sample: 3, Evidence: 3},
			Recommended: true,
		},
		{
			CandidateID: "cand_evidence_heavy",
			Cause:       "候选原因 C：证据版本优先，只让最新核验口径占据管理层视野",
			Basis:       "原始权重 3/2/5（归一化 0.30/0.20/0.50）；适用于口径切换期，作为对照候选演练。",
			Raw:         model.RawWeights{Change: 3, Sample: 2, Evidence: 5},
		},
	}
}

func names(metrics []model.Metric) map[string]string {
	out := map[string]string{}
	for _, m := range metrics {
		out[m.ID] = m.Name
	}
	return out
}

func buildNotes(r rank.Ranking) []string {
	var notes []string
	for _, ex := range r.Excluded {
		rel := 0.0
		for _, it := range r.Items {
			if it.MetricID == ex.MetricID && it.Signals != nil {
				rel = it.Signals.Magnitude
			}
		}
		notes = append(notes, fmt.Sprintf(
			"陷阱指标 %s 变化幅度 %.0f%% 但被排除：%s",
			ex.MetricID, rel*100, joinReasons(ex.ExcludeReasons)))
	}
	if len(r.Included) > 0 {
		top := r.Included[0]
		notes = append(notes, fmt.Sprintf(
			"榜首 %s（%s）：综合分 %.3f，变化因子 %.2f/样本因子 %.2f/证据因子 %.2f",
			top.MetricID, top.Name, top.Score,
			top.Factors.Change, top.Factors.Sample, top.Factors.Evidence))
	}
	return notes
}

func joinReasons(rs []string) string {
	out := ""
	for i, r := range rs {
		if i > 0 {
			out += "；"
		}
		out += r
	}
	return out
}

func runCandidate(id, cause, basis string, raw model.RawWeights,
	scales model.Scales, metrics []model.Metric, recommended bool) CandidateResult {
	w := weights.Normalize(raw)
	r := rank.Run(id, w, scales, metrics)

	order := make([]string, 0, len(r.Included))
	var top3 []string
	for _, it := range r.Included {
		order = append(order, it.MetricID)
		if len(top3) < 3 {
			top3 = append(top3, it.MetricID)
		}
	}
	excluded := make([]string, 0, len(r.Excluded))
	for _, it := range r.Excluded {
		excluded = append(excluded, it.MetricID)
	}
	return CandidateResult{
		CandidateID:         id,
		Cause:               cause,
		Basis:               basis,
		RawWeights:          raw,
		Weights:             w,
		Order:               order,
		Names:               names(metrics),
		Top3:                top3,
		Excluded:            excluded,
		RankDeltaVsBaseline: map[string]int{},
		Notes:               buildNotes(r),
		Recommended:         recommended,
	}
}

// Run 在 mock 指标集上演练基线与全部候选。
func Run(ranAt string, scales model.Scales, metrics []model.Metric, candidates []Candidate) Report {
	baselineRaw := model.RawWeights{Change: 8, Sample: 1, Evidence: 1}
	baseline := runCandidate(
		"baseline",
		"朴素基线：只按变化幅度直觉排序（幅度权重最高）",
		"幅度越大越该靠前的原始假设",
		baselineRaw, scales, metrics, false)

	baseRank := map[string]int{}
	for i, id := range baseline.Order {
		baseRank[id] = i + 1
	}
	baseline.RankDeltaVsBaseline = map[string]int{}
	for _, id := range baseline.Order {
		baseline.RankDeltaVsBaseline[id] = 0
	}

	results := make([]CandidateResult, 0, len(candidates))
	recommendedID := ""
	var recommendedBasis string
	for _, c := range candidates {
		res := runCandidate(c.CandidateID, c.Cause, c.Basis, c.Raw, scales, metrics, c.Recommended)
		for i, id := range res.Order {
			res.RankDeltaVsBaseline[id] = (i + 1) - baseRank[id]
		}
		results = append(results, res)
		if c.Recommended {
			recommendedID = c.CandidateID
			recommendedBasis = c.Basis
		}
	}

	return Report{
		SchemaVersion: "summaryrank.rehearsal/v1",
		RanAt:         ranAt,
		Scales:        scales,
		Baseline:      baseline,
		Candidates:    results,
		RecommendedID: recommendedID,
		Recommendation: fmt.Sprintf("采用候选 %s：%s；依据：%s",
			recommendedID, causeOf(candidates, recommendedID), recommendedBasis),
	}
}

func causeOf(cs []Candidate, id string) string {
	for _, c := range cs {
		if c.CandidateID == id {
			return c.Cause
		}
	}
	return ""
}
