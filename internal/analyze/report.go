package analyze

// 报告结构：保留每次分析的原始统计结果，并按题目版本维护历史。

type Distribution struct {
	Option  string  `json:"option"`
	Count   int     `json:"count"`
	Share   float64 `json:"share"`
	Correct bool    `json:"correct"`
}

type GroupResult struct {
	GroupID        string         `json:"group_id"`
	Label          string         `json:"label"`
	Language       string         `json:"language"`
	Curriculum     string         `json:"curriculum"`
	N              int            `json:"n"`
	Correct        int            `json:"correct"`
	CorrectRate    float64        `json:"correct_rate"`
	MeetsThreshold bool           `json:"meets_threshold"`
	Distribution   []Distribution `json:"distribution"`
}

type Comparison struct {
	GroupID         string  `json:"group_id"`
	ReferenceID     string  `json:"reference_id"`
	MeetsThreshold  bool    `json:"meets_threshold"`
	Z               float64 `json:"z"`
	PValue          float64 `json:"p_value"`
	RateGap         float64 `json:"rate_gap"`
	EffectSize      float64 `json:"effect_size"`
	Significant     bool    `json:"significant"`
	Chi2            float64 `json:"chi2"`
	Chi2PValue      float64 `json:"chi2_p_value"`
	Chi2Significant bool    `json:"chi2_significant"`
	Chi2Unreliable  bool    `json:"chi2_unreliable"`
	MinExpected     float64 `json:"min_expected"`
	Flagged         bool    `json:"flagged"`
	SuspectedCause  string  `json:"suspected_cause"`
	Reason          string  `json:"reason"`
}

type ItemReport struct {
	ItemID      string           `json:"item_id"`
	ItemVersion string           `json:"item_version"`
	IsCurrent   bool             `json:"is_current"`
	Status      string           `json:"status"`
	TeacherNote *TeacherNoteInfo `json:"teacher_note,omitempty"`
	Groups      []GroupResult    `json:"groups"`
	Comparisons []Comparison     `json:"comparisons"`
	AnyFlag     bool             `json:"any_flag"`
}

type TeacherNoteInfo struct {
	Teacher    string `json:"teacher"`
	Conclusion string `json:"conclusion"`
	Note       string `json:"note"`
	RecordedAt string `json:"recorded_at"`
}

type RunRecord struct {
	RanAt      string         `json:"ran_at"`
	Thresholds ThresholdsView `json:"thresholds"`
	Items      []ItemReport   `json:"items"`
}

type ThresholdsView struct {
	MinGroupSample    int     `json:"min_group_sample"`
	Alpha             float64 `json:"alpha"`
	MinEffectSize     float64 `json:"min_effect_size"`
	MinOptionExpected float64 `json:"min_option_expected"`
}

type VersionHistory struct {
	ItemID      string      `json:"item_id"`
	ItemVersion string      `json:"item_version"`
	Current     bool        `json:"current"`
	Latest      *RunRecord  `json:"latest,omitempty"`
	Runs        []RunRecord `json:"runs"`
}

type Report struct {
	GeneratedAt      string                      `json:"generated_at"`
	ReferenceGroupID string                      `json:"reference_group_id"`
	Thresholds       ThresholdsView              `json:"thresholds"`
	Items            []ItemReport                `json:"items"`
	VersionHistory   map[string][]VersionHistory `json:"version_history"`
}
