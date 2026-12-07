package domain

import "time"

// Question 是学生提出的原始问题。
// CourseID 与 AskedAt 是问题自身的不可变坐标：
// 重跑聚簇、调整阈值、拆分、合并不允许改写这两个字段。
type Question struct {
	ID        string    `json:"id"`
	CourseID  string    `json:"courseId"`
	ChapterID string    `json:"chapterId"`
	Text      string    `json:"text"`
	AskedAt   time.Time `json:"askedAt"`
	Tokens    []string  `json:"tokens,omitempty"`
	Concepts  []Concept `json:"concepts,omitempty"`
}

// Concept 是本地 mock 给出的语义标注，全部来自内置规则，无网络调用。
// 一个问题可以带多个候选概念（多义词），按置信度降序排列。
type Concept struct {
	Name       string  `json:"name"`
	Confidence float64 `json:"confidence"`
	Source     string  `json:"source"`
	Polysemy   bool    `json:"polysemy,omitempty"`
	Context    string  `json:"context,omitempty"`
}

// Cluster 是当前有效的问题簇。细簇的身份由 (课程, 章节, 概念)
// 确定性签名决定，因此重跑会得到相同 ID，人工命名可以原样挂回。
type Cluster struct {
	ID               string       `json:"id"`
	Kind             string       `json:"kind"`
	Signature        string       `json:"signature"`
	CourseID         string       `json:"courseId"`
	ChapterID        string       `json:"chapterId"`
	Concept          string       `json:"concept"`
	AutoName         string       `json:"autoName"`
	ManualName       string       `json:"manualName,omitempty"`
	QuestionIDs      []string     `json:"questionIds"`
	RepresentativeID string       `json:"representativeId"`
	Representative   RepSource    `json:"representative"`
	AbsorbedBy       string       `json:"absorbedBy,omitempty"`
	MergedFrom       []string     `json:"mergedFrom,omitempty"`
	SplitBasis       []SplitBasis `json:"splitBasis,omitempty"`
	CreatedAt        time.Time    `json:"createdAt"`
	UpdatedAt        time.Time    `json:"updatedAt"`
}

// RepSource 说明代表问题是怎么选出来的，来源信息随 JSON 保留。
type RepSource struct {
	Rule       string  `json:"rule"`
	Confidence float64 `json:"confidence,omitempty"`
	Detail     string  `json:"detail,omitempty"`
}

// SplitBasis 记录一次多义拆分的依据：命中的 mock 规则、
// 上下文证据与被划入该子簇的问题，全部落盘，可审计、可回溯。
type SplitBasis struct {
	At         time.Time `json:"at"`
	ParentID   string    `json:"parentId"`
	SubConcept string    `json:"subConcept"`
	Source     string    `json:"source"`
	Context    string    `json:"context"`
	MemberIDs  []string  `json:"memberIds"`
}

// ArchivedCluster 保留被合并/拆分取代的旧簇，使合并结果可以拆回细组。
type ArchivedCluster struct {
	Cluster    Cluster   `json:"cluster"`
	Reason     string    `json:"reason"`
	Superseded string    `json:"supersededBy"`
	At         time.Time `json:"at"`
}

// Operation 是人工/系统操作的留痕，按时间顺序追加，不改写历史。
type Operation struct {
	Kind      string         `json:"kind"`
	At        time.Time      `json:"at"`
	Actor     string         `json:"actor"`
	Threshold float64        `json:"threshold,omitempty"`
	Detail    map[string]any `json:"detail,omitempty"`
}

// QuestionLink 是跨课程的相似旁证。只作参考，永远不参与聚簇决策。
type QuestionLink struct {
	QuestionID  string  `json:"questionId"`
	OtherID     string  `json:"otherId"`
	CourseID    string  `json:"courseId"`
	OtherCourse string  `json:"otherCourseId"`
	Score       float64 `json:"score"`
	Reason      string  `json:"reason"`
}

// Event 记录流程中发生的关键事项，便于审计重跑与人工干预。
type Event struct {
	At      time.Time `json:"at"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
}
