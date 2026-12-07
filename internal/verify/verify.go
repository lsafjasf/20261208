// Package verify 在本地 mock 数据上校验历史问答的证据是否仍可采信。
// 证据由 项目 + 专业 + 修订号 共同限定；图纸替换后，引用旧图号、
// 旧坐标的问答即使文字看起来相似也判失效，且只失效相关问答。
package verify

import (
	"fmt"

	"drawingqa/internal/loc"
	"drawingqa/internal/model"
)

const (
	StatusValid   = "可采信"
	StatusStale   = "证据过期"
	StatusInvalid = "失效"
)

// Event 是一次判定的追溯事件，含代码定位与数据来源。
type Event struct {
	At      string `json:"at"`
	Step    string `json:"step"`
	Detail  string `json:"detail"`
	CodeLoc string `json:"codeLoc"`
	Source  string `json:"source,omitempty"`
}

// CitationVerdict 是单条引用的判定结果。
type CitationVerdict struct {
	Citation     model.Citation     `json:"citation"`
	Status       string             `json:"status"`
	Reason       string             `json:"reason"`
	Matched      *model.Annotation  `json:"matched,omitempty"`
	SimilarHits  []model.Annotation `json:"similarHits,omitempty"`
	ReplayedFrom string             `json:"replayedFrom,omitempty"`
	CodeLoc      string             `json:"codeLoc"`
}

// QAVerdict 是一条问答的整体判定。
type QAVerdict struct {
	QA        model.QA          `json:"qa"`
	Status    string            `json:"status"`
	Reasons   []string          `json:"reasons"`
	Citations []CitationVerdict `json:"citations"`
}

// DataStore 是校验所需的 mock 回放能力。
type DataStore interface {
	Project() model.Project
	Archive() model.QAArchive
	Drawing(drawingNo string) (model.Drawing, error)
	Replay(projectID, discipline, drawingNo, revision string) ([]model.Annotation, error)
	Filter(discipline, drawingNo, revision string) ([]model.Annotation, error)
	ScanCurrent(discipline string) ([]model.Annotation, error)
}

// Verifier 在共享项目空间内执行交叉过滤与失效判定。
type Verifier struct {
	store  DataStore
	events []Event
}

// New 创建校验器。
func New(store DataStore) *Verifier {
	return &Verifier{store: store}
}

// Events 返回本次校验累积的追溯事件。
func (v *Verifier) Events() []Event { return v.events }

func (v *Verifier) log(step, detail, source string) {
	v.events = append(v.events, Event{
		At:      clockNow(),
		Step:    step,
		Detail:  detail,
		CodeLoc: loc.Here(1),
		Source:  source,
	})
}

// VerifyAll 校验档案中的每条问答；一条问答失效不影响其他问答。
func (v *Verifier) VerifyAll() []QAVerdict {
	archive := v.store.Archive()
	verdicts := make([]QAVerdict, 0, len(archive.QAs))
	for _, qa := range archive.QAs {
		verdicts = append(verdicts, v.VerifyQA(qa))
	}
	return verdicts
}

// VerifyQA 校验单条问答，结论优先级：失效 > 证据过期 > 可采信。
func (v *Verifier) VerifyQA(qa model.QA) QAVerdict {
	out := QAVerdict{QA: qa, Status: StatusValid}
	for _, c := range qa.Citations {
		cv := v.verifyCitation(qa, c)
		out.Citations = append(out.Citations, cv)
		switch cv.Status {
		case StatusInvalid:
			out.Status = StatusInvalid
			out.Reasons = append(out.Reasons, cv.Reason)
		case StatusStale:
			if out.Status != StatusInvalid {
				out.Status = StatusStale
			}
			out.Reasons = append(out.Reasons, cv.Reason)
		}
	}
	if len(out.Reasons) == 0 {
		out.Reasons = []string{"全部引用与当前修订标注的图号、专业、修订、坐标一致"}
	}
	v.log("问答判定", fmt.Sprintf("%s => %s", qa.ID, out.Status), "")
	return out
}
