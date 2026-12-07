package verify

import (
	"fmt"
	"time"

	"drawingqa/internal/loc"
	"drawingqa/internal/model"
)

func clockNow() string {
	return time.Now().Format(time.RFC3339)
}

// RejectedHit 记录一次被拒绝的近似复用尝试及其原因。
type RejectedHit struct {
	Annotation model.Annotation `json:"annotation"`
	Reason     string           `json:"reason"`
	CodeLoc    string           `json:"codeLoc"`
}

// QueryResult 是一次证据查询的可追溯结果。
type QueryResult struct {
	ProjectID  string             `json:"projectId"`
	Discipline string             `json:"discipline"`
	DrawingNo  string             `json:"drawingNo"`
	Revision   string             `json:"revision"`
	Accepted   []model.Annotation `json:"accepted"`
	Rejected   []RejectedHit      `json:"rejected"`
	CodeLoc    string             `json:"codeLoc"`
}

// Query 以 项目+专业+修订 交叉过滤取证据；跨专业、跨修订的相似标注
// 一律列入 rejected 并写明原因，而不是静默复用。
func (v *Verifier) Query(projectID, discipline, drawingNo, revision string) QueryResult {
	out := QueryResult{
		ProjectID:  projectID,
		Discipline: discipline,
		DrawingNo:  drawingNo,
		Revision:   revision,
		Accepted:   []model.Annotation{},
		Rejected:   []RejectedHit{},
		CodeLoc:    loc.Here(0),
	}
	proj := v.store.Project()
	if projectID != proj.ID {
		v.log("项目隔离", fmt.Sprintf("查询项目 %q 非当前空间 %q", projectID, proj.ID), "")
		return out
	}

	accepted, err := v.store.Filter(discipline, drawingNo, revision)
	if err != nil {
		v.log("查询失败", err.Error(), "")
		return out
	}
	out.Accepted = accepted

	// 扫描整个共享项目空间，把所有“图号相同但专业/修订不符”的标注显式拒绝。
	for _, d := range proj.Drawings {
		revs := append([]string{}, d.Revisions...)
		for _, rev := range revs {
			got, err := v.store.Replay(proj.ID, d.Discipline, d.DrawingNo, rev)
			if err != nil {
				continue
			}
			for _, a := range got {
				if a.DrawingNo != drawingNo {
					continue
				}
				if a.Discipline == discipline && a.Revision == revision {
					continue
				}
				reason := "专业或修订不匹配，禁止按图号近似复用"
				if a.Discipline != discipline {
					reason = fmt.Sprintf("跨专业复用被拒: 标注属 %q，查询专业为 %q", a.Discipline, discipline)
				} else {
					reason = fmt.Sprintf("跨修订复用被拒: 标注为 %s，查询修订为 %s", a.Revision, revision)
				}
				out.Rejected = append(out.Rejected, RejectedHit{
					Annotation: a,
					Reason:     reason,
					CodeLoc:    loc.Here(0),
				})
			}
		}
	}
	v.log("交叉过滤查询",
		fmt.Sprintf("%s/%s/%s/%s: 采纳 %d 条, 拒绝 %d 条",
			projectID, discipline, drawingNo, revision, len(out.Accepted), len(out.Rejected)),
		"")
	return out
}
