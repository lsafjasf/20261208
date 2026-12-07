package domain

// Snippet 是论文中可回溯的来源片段，按论文分别保留。
type Snippet struct {
	SnippetID string `json:"snippet_id"`
	Text      string `json:"text"`
}

// SampleConditions 记录该条证据的样本条件，冲突时必须原样保留。
type SampleConditions struct {
	N            int      `json:"n"`
	Population   string   `json:"population"`
	Intervention string   `json:"intervention"`
	Duration     string   `json:"duration"`
	Control      string   `json:"control"`
	Measures     []string `json:"measures"`
}

// Evidence 是单篇论文中一条可比对的实验证据。
type Evidence struct {
	EvidenceID       string           `json:"evidence_id"`
	SnippetID        string           `json:"snippet_id"`
	ObjectRaw        string           `json:"object_raw"`
	MethodRaw        string           `json:"method_raw"`
	Direction        string           `json:"direction"`
	Effect           string           `json:"effect"`
	Conclusion       string           `json:"conclusion"`
	SampleConditions SampleConditions `json:"sample_conditions"`
}

// Paper 是按论文组织的输入单元，片段与证据随论文整体保留。
type Paper struct {
	PaperID  string     `json:"paper_id"`
	Title    string     `json:"title"`
	Authors  []string   `json:"authors"`
	Year     int        `json:"year"`
	Snippets []Snippet  `json:"snippets"`
	Evidence []Evidence `json:"evidence"`
}

// EvidenceRecord 是写入各论文 JSON 的证据记录，附论文元数据与规范维度。
type EvidenceRecord struct {
	PaperID          string           `json:"paper_id"`
	Title            string           `json:"title"`
	EvidenceID       string           `json:"evidence_id"`
	SnippetID        string           `json:"snippet_id"`
	SnippetText      string           `json:"snippet_text"`
	ObjectRaw        string           `json:"object_raw"`
	MethodRaw        string           `json:"method_raw"`
	ObjectCanonical  string           `json:"object_canonical"`
	MethodCanonical  string           `json:"method_canonical"`
	Direction        string           `json:"direction"`
	Effect           string           `json:"effect"`
	Conclusion       string           `json:"conclusion"`
	SampleConditions SampleConditions `json:"sample_conditions"`
}

// PaperReport 是单篇论文的输出，来源片段与冲突单元按论文分别保留。
type PaperReport struct {
	PaperID  string           `json:"paper_id"`
	Title    string           `json:"title"`
	Authors  []string         `json:"authors"`
	Year     int              `json:"year"`
	Snippets []Snippet        `json:"snippets"`
	Records  []EvidenceRecord `json:"records"`
	// ConflictCellKeys 是该论文证据命中的未解决冲突单元。
	ConflictCellKeys []string `json:"conflict_cell_keys"`
}

// 结论方向取值。
const (
	DirectionPositive = "positive"
	DirectionNegative = "negative"
	DirectionNeutral  = "neutral"
	DirectionUnknown  = "unknown"
)
