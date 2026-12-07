package model

// Group 描述一个受测群体，按语言与课程版本划分。
type Group struct {
	ID         string `json:"group_id"`
	Language   string `json:"language"`
	Curriculum string `json:"curriculum"`
	Label      string `json:"label"`
}

// ItemVersion 是一道题目的某个版本（原题或修订题）。
type ItemVersion struct {
	Version        string                       `json:"version"`
	RevisedFrom    string                       `json:"revised_from,omitempty"`
	RevisionReason string                       `json:"revision_reason,omitempty"`
	Curriculum     string                       `json:"curriculum"`
	Text           map[string]string            `json:"text"`
	Options        map[string]map[string]string `json:"options"`
	Answer         string                       `json:"answer"`
}

// Item 聚合同一道题的全部版本。
type Item struct {
	ID             string        `json:"item_id"`
	CurrentVersion string        `json:"current_version"`
	Versions       []ItemVersion `json:"versions"`
}

// Response 是一条本地 mock 的答题记录。
type Response struct {
	ID          string `json:"response_id"`
	GroupID     string `json:"group_id"`
	ItemID      string `json:"item_id"`
	ItemVersion string `json:"item_version"`
	Language    string `json:"language"`
	Curriculum  string `json:"curriculum"`
	Selected    string `json:"selected"`
	Correct     bool   `json:"correct"`
}

// ResponseFile 是 mock 样本文件，群体定义随样本一并保存。
type ResponseFile struct {
	Seed        int        `json:"seed"`
	GeneratedAt string     `json:"generated_at"`
	Groups      []Group    `json:"groups"`
	Responses   []Response `json:"responses"`
}

// Thresholds 是样本门槛与统计判定参数，独立 JSON 保存。
type Thresholds struct {
	MinGroupSample    int     `json:"min_group_sample"`
	Alpha             float64 `json:"alpha"`
	MinEffectSize     float64 `json:"min_effect_size"`
	MinOptionExpected float64 `json:"min_option_expected"`
}

// TeacherNote 是教师说明，按题目+版本绑定，独立 JSON 保存。
type TeacherNote struct {
	ItemID     string `json:"item_id"`
	Version    string `json:"version"`
	Teacher    string `json:"teacher"`
	Conclusion string `json:"conclusion"`
	Note       string `json:"note"`
	RecordedAt string `json:"recorded_at"`
}

type TeacherNoteFile struct {
	Notes []TeacherNote `json:"notes"`
}

type ItemFile struct {
	Items []Item `json:"items"`
}
