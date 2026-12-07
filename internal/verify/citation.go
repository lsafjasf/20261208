package verify

import (
	"fmt"

	"drawingqa/internal/loc"
	"drawingqa/internal/mockstore"
	"drawingqa/internal/model"
)

func (v *Verifier) verifyCitation(qa model.QA, c model.Citation) CitationVerdict {
	verdict := CitationVerdict{
		Citation:    c,
		CodeLoc:     loc.Here(1),
		SimilarHits: []model.Annotation{},
	}
	proj := v.store.Project()

	drawing, err := v.store.Drawing(c.DrawingNo)
	if err != nil {
		verdict.Status = StatusInvalid
		verdict.Reason = err.Error()
		v.log("图号校验", fmt.Sprintf("%s: %s", qa.ID, verdict.Reason), "")
		return verdict
	}

	// 专业交叉过滤：引用的专业必须与图纸所属专业一致，
	// 共享项目空间里不能拿别的专业标注复用答复。
	if c.Discipline != drawing.Discipline {
		verdict.Status = StatusInvalid
		verdict.Reason = fmt.Sprintf("专业交叉过滤失败: 引用专业 %q 与图号 %s 所属专业 %q 不符",
			c.Discipline, c.DrawingNo, drawing.Discipline)
		v.log("专业过滤", fmt.Sprintf("%s: %s", qa.ID, verdict.Reason), "")
		return verdict
	}

	// 回放引用所声称修订的旧标注（本地 mock 快照）。
	if _, err := v.store.Replay(proj.ID, c.Discipline, c.DrawingNo, c.Revision); err != nil {
		verdict.Status = StatusInvalid
		verdict.Reason = fmt.Sprintf("旧标注回放失败: %v", err)
		v.log("回放失败", fmt.Sprintf("%s: %s", qa.ID, verdict.Reason), "")
		return verdict
	}
	verdict.ReplayedFrom = mockFile(c.Discipline, c.DrawingNo, c.Revision)

	// 图纸替换：引用修订已不在当前版本，旧图号/坐标答复一律不可继续采信。
	if c.Revision != drawing.CurrentRev {
		event, ok := replacementFor(drawing, c.Revision)
		if ok {
			verdict.Status = StatusInvalid
			verdict.Reason = fmt.Sprintf("图纸已替换: %s 修订 %s 于 %s 失效，现行为 %s（%s）；"+
				"旧坐标 %s 不得继续采信",
				c.DrawingNo, c.Revision, event.At, drawing.CurrentRev, event.Reason, coordText(c.Coord))
		} else {
			verdict.Status = StatusStale
			verdict.Reason = fmt.Sprintf("引用过期修订 %s，项目现行修订为 %s", c.Revision, drawing.CurrentRev)
		}
		verdict.SimilarHits = v.findSimilar(c, drawing.CurrentRev)
		v.log("替换/过期判定", fmt.Sprintf("%s: %s", qa.ID, verdict.Reason), verdict.ReplayedFrom)
		return verdict
	}

	// 当前修订：按 项目+专业+修订+图号 交叉过滤后核对坐标与文字。
	current, err := v.store.Filter(c.Discipline, c.DrawingNo, drawing.CurrentRev)
	if err != nil {
		verdict.Status = StatusInvalid
		verdict.Reason = fmt.Sprintf("当前修订过滤失败: %v", err)
		return verdict
	}
	if matched, ok := findExact(current, c); ok {
		verdict.Status = StatusValid
		verdict.Matched = &matched
		verdict.Reason = fmt.Sprintf("命中现行标注 %s @ %s，来源 %s",
			matched.ID, coordText(matched.Coord), matched.Source.File)
		v.log("现行命中", fmt.Sprintf("%s: %s", qa.ID, verdict.Reason), matched.Source.File)
		return verdict
	}

	verdict.Status = StatusStale
	verdict.Reason = fmt.Sprintf("现行修订 %s 中找不到坐标 %s、轴线 %s 的标注，答案坐标已漂移",
		drawing.CurrentRev, coordText(c.Coord), c.Axis)
	verdict.SimilarHits = v.findSimilar(c, drawing.CurrentRev)
	v.log("坐标漂移", fmt.Sprintf("%s: %s", qa.ID, verdict.Reason), verdict.ReplayedFrom)
	return verdict
}

func replacementFor(d model.Drawing, oldRev string) (model.ReplacementEvent, bool) {
	for _, e := range d.ReplaceEvents {
		if e.OldRevision == oldRev {
			return e, true
		}
	}
	return model.ReplacementEvent{}, false
}

func findExact(annotations []model.Annotation, c model.Citation) (model.Annotation, bool) {
	for _, a := range annotations {
		if a.Axis == c.Axis && a.Coord == c.Coord && a.Text == c.TextSnippet {
			return a, true
		}
	}
	return model.Annotation{}, false
}

// findSimilar 只在同一专业内找“看起来相似”的现行标注，
// 用于报告里并列追溯；相似不等于可采信。
func (v *Verifier) findSimilar(c model.Citation, currentRev string) []model.Annotation {
	current, err := v.store.ScanCurrent(c.Discipline)
	if err != nil {
		return nil
	}
	key := mockstore.SimilarityKey(c.TextSnippet)
	var hits []model.Annotation
	for _, a := range current {
		if a.Revision != currentRev {
			continue
		}
		if mockstore.SimilarityKey(a.Text) == key {
			hits = append(hits, a)
		}
	}
	return hits
}

func coordText(c model.Coordinate) string {
	return fmt.Sprintf("(%d,%d)", c.X, c.Y)
}

func mockFile(discipline, drawingNo, revision string) string {
	return fmt.Sprintf("annotations/%s_%s_%s.json", discipline, drawingNo, revision)
}
