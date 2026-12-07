package model

import "encoding/json"

// Coordinate 是标注在图纸上的定位坐标（毫米网格）。
type Coordinate struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Source 记录一条证据的来源与运行时定位。
type Source struct {
	File     string `json:"file"`
	Revision string `json:"revision"`
	CodeLoc  string `json:"codeLoc,omitempty"`
}

// Annotation 是某专业某修订图纸上的一条本地 mock 标注。
type Annotation struct {
	ID         string     `json:"id"`
	ProjectID  string     `json:"projectId"`
	Discipline string     `json:"discipline"`
	DrawingNo  string     `json:"drawingNo"`
	Revision   string     `json:"revision"`
	Axis       string     `json:"axis"`
	Coord      Coordinate `json:"coord"`
	Text       string     `json:"text"`
	Source     Source     `json:"source"`
}

// Drawing 描述一张图纸及其替换（换版）历史。
type Drawing struct {
	DrawingNo     string             `json:"drawingNo"`
	Discipline    string             `json:"discipline"`
	CurrentRev    string             `json:"currentRev"`
	Revisions     []string           `json:"revisions"`
	ReplaceEvents []ReplacementEvent `json:"replaceEvents"`
}

// ReplacementEvent 表示一次图纸替换：旧修订失效，启用新修订。
type ReplacementEvent struct {
	OldRevision string `json:"oldRevision"`
	NewRevision string `json:"newRevision"`
	At          string `json:"at"`
	Reason      string `json:"reason"`
}

// Project 是多专业共享的项目空间。
type Project struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Disciplines []string  `json:"disciplines"`
	Drawings    []Drawing `json:"drawings"`
}

// Citation 是问答里对图号、修订与坐标的引用。
type Citation struct {
	DrawingNo   string     `json:"drawingNo"`
	Revision    string     `json:"revision"`
	Discipline  string     `json:"discipline"`
	Axis        string     `json:"axis"`
	Coord       Coordinate `json:"coord"`
	TextSnippet string     `json:"textSnippet"`
}

// QA 是历史问答档案，evidence 限定其可采信的项目/专业/修订。
type QA struct {
	ID        string     `json:"id"`
	ProjectID string     `json:"projectId"`
	Question  string     `json:"question"`
	Answer    string     `json:"answer"`
	Citations []Citation `json:"citations"`
}

// QAArchive 是 mock 的问答档案文件。
type QAArchive struct {
	ProjectID string `json:"projectId"`
	QAs       []QA   `json:"qas"`
}

// Encode 以稳定缩进输出 JSON。
func Encode(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}
