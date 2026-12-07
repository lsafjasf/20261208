// Package summary 负责摘要重新生成与逐段比对。
// 旧摘要版本先归档到 JSON 工程文件，再和锁定文本逐段对比；
// 任何差异都只标记状态，不直接替换人工确认过的内容。
package summary

import (
	"fmt"
	"time"

	"classroom/internal/domain"
	"classroom/internal/mockas"
)

type Diff struct {
	ParagraphID   string
	OldText       string
	NewText       string
	BoundaryMoved bool
	Status        string
	Reason        string
}

type Report struct {
	Revision    int
	Diffs       []Diff
	NeedsReview int
	Archived    bool
}

// Regenerate 重新生成摘要：先把当前版本写入 history（随 JSON 落盘），
// 再生成新草稿并与锁定文本逐段比对。boundaryMoved 传入重转写阶段
// 发现的相邻发言边界变化段，这些段落直接退回人工选择。
func Regenerate(p *domain.Project, sm *mockas.Summarizer, boundaryMoved []string, at time.Time) (Report, error) {
	if !p.Timeline.Locked {
		return Report{}, fmt.Errorf("时间坐标尚未锁定，不能重新生成摘要")
	}
	rep := Report{}
	if p.Summary.Current != nil {
		old := *p.Summary.Current
		p.Summary.History = append(p.Summary.History, old)
		rep.Archived = true
	}
	draft := sm.Draft(p.Transcript.Segments)
	newRevision := 1
	if p.Summary.Current != nil {
		newRevision = p.Summary.Current.Revision + 1
	}
	version := &domain.SummaryVersion{
		Revision: newRevision, GeneratedAt: at,
		Source: "mock_auto_summary", Paragraphs: draft,
	}
	rep.Revision = newRevision
	var oldPara map[string]domain.SummaryParagraph
	if rep.Archived {
		oldPara = map[string]domain.SummaryParagraph{}
		for _, para := range p.Summary.History[len(p.Summary.History)-1].Paragraphs {
			oldPara[para.ID] = para
		}
	}
	for i := range version.Paragraphs {
		para := &version.Paragraphs[i]
		d := Diff{ParagraphID: para.ID, NewText: para.Text, Status: para.Status}
		if hits(para.SegmentIDs, boundaryMoved) {
			para.Status = domain.StatusBlocked
			d.BoundaryMoved = true
			d.Status, d.Reason = domain.StatusBlocked, "相邻发言边界变化，退回人工选择"
		}
		if rep.Archived {
			if old, ok := oldPara[para.ID]; ok {
				d.OldText = old.Text
				if old.Text != para.Text && old.Status == domain.StatusAccepted && para.Status != domain.StatusBlocked {
					para.Status = domain.StatusBlocked
					d.Status, d.Reason = domain.StatusBlocked, "与已确认的锁定文本不一致，退回人工选择"
				}
			}
		}
		if para.Status == domain.StatusPending {
			rep.NeedsReview++
		}
		if para.Status == domain.StatusBlocked {
			rep.NeedsReview++
		}
		rep.Diffs = append(rep.Diffs, d)
	}
	p.Summary.Current = version
	p.Summary.Approved = false
	p.UpdatedAt = at
	p.Events = append(p.Events, domain.Event{
		At: at, Kind: "summary.regenerated",
		Detail: fmt.Sprintf("生成摘要修订版 r%d，%d 段待人工处理", newRevision, rep.NeedsReview),
	})
	return rep, nil
}

func hits(segmentIDs []string, wanted []string) bool {
	set := map[string]bool{}
	for _, id := range wanted {
		set[id] = true
	}
	for _, id := range segmentIDs {
		if set[id] {
			return true
		}
	}
	return false
}

// MarkBoundaryMoved 由重转写拦截结果驱动：受影响段对应的摘要段落
// 标记为相邻发言边界变化，等待人工选择，不允许直接替换。
func MarkBoundaryMoved(p *domain.Project, segmentIDs []string) {
	if p.Summary.Current == nil {
		return
	}
	hit := map[string]bool{}
	for _, id := range segmentIDs {
		hit[id] = true
	}
	for i := range p.Summary.Current.Paragraphs {
		para := &p.Summary.Current.Paragraphs[i]
		for _, sid := range para.SegmentIDs {
			if !hit[sid] {
				continue
			}
			para.Status = domain.StatusBlocked
			para.Note = "相邻发言边界发生变化，退回人工选择，禁止整段自动替换"
		}
	}
}

// Resolve 人工处理单个段落：接受或拒绝，并写回状态。
func Resolve(p *domain.Project, paragraphID, decision, note string, at time.Time) error {
	if p.Summary.Current == nil {
		return fmt.Errorf("当前没有摘要版本")
	}
	for i := range p.Summary.Current.Paragraphs {
		para := &p.Summary.Current.Paragraphs[i]
		if para.ID != paragraphID {
			continue
		}
		switch decision {
		case domain.StatusAccepted, domain.StatusRejected:
			para.Status, para.Note = decision, note
			p.UpdatedAt = at
			p.Events = append(p.Events, domain.Event{
				At: at, Kind: "summary.resolved", Detail: paragraphID,
			})
			return nil
		default:
			return fmt.Errorf("未知人工决定: %s", decision)
		}
	}
	return fmt.Errorf("找不到摘要段落 %s", paragraphID)
}
