// Package retranscribe 实现“只重转写受影响段”的增量流程，
// 并在套用结果前对照锁定时间坐标，防止覆盖人工锁定的边界。
package retranscribe

import (
	"fmt"
	"time"

	"classroom/internal/domain"
	"classroom/internal/mockas"
)

type BoundaryMismatch struct {
	SegmentID        string
	LockedStartMS    int64
	LockedEndMS      int64
	CandidateStartMS int64
	CandidateEndMS   int64
}

func (m BoundaryMismatch) Error() string {
	return fmt.Sprintf("段 %s 的相邻发言边界变化(锁定 %d-%d，候选 %d-%d)，退回人工选择",
		m.SegmentID, m.LockedStartMS, m.LockedEndMS, m.CandidateStartMS, m.CandidateEndMS)
}

type Report struct {
	AffectedIDs []string
	ReplacedIDs []string
	Mismatches  []BoundaryMismatch
}

// Run 只对与 target 相交的锁定区间重新转写。
// 文本可换，边界不可自动改：候选边界与锁定坐标不一致时整段拦截。
func Run(p *domain.Project, tr *mockas.Transcriber, target domain.TimeRange, scenario string, at time.Time) (Report, error) {
	if !p.Timeline.Locked {
		return Report{}, fmt.Errorf("时间坐标尚未锁定，不能重转写")
	}
	affected := affectedRanges(p.Timeline.Ranges, target)
	if len(affected) == 0 {
		return Report{}, fmt.Errorf("目标区间 %d-%d 没有覆盖任何锁定段", target.StartMS, target.EndMS)
	}
	candidates, err := tr.Retranscribe(affected, scenario)
	if err != nil {
		return Report{}, err
	}
	rep := Report{}
	for _, r := range affected {
		rep.AffectedIDs = append(rep.AffectedIDs, r.ID)
	}
	locked := map[string]domain.TimeRange{}
	for _, r := range p.Timeline.Ranges {
		locked[r.ID] = r
	}
	for _, cand := range candidates {
		lock := locked[cand.ID]
		if cand.StartMS != lock.StartMS || cand.EndMS != lock.EndMS {
			rep.Mismatches = append(rep.Mismatches, BoundaryMismatch{
				SegmentID:     cand.ID,
				LockedStartMS: lock.StartMS, LockedEndMS: lock.EndMS,
				CandidateStartMS: cand.StartMS, CandidateEndMS: cand.EndMS,
			})
			continue
		}
		replaceSegment(p, cand, at)
		rep.ReplacedIDs = append(rep.ReplacedIDs, cand.ID)
	}
	if len(rep.Mismatches) > 0 {
		p.Events = append(p.Events, domain.Event{
			At: at, Kind: "retranscribe.blocked",
			Detail:  fmt.Sprintf("%d 段边界变化，退回人工选择", len(rep.Mismatches)),
			Payload: rep.Mismatches,
		})
	}
	p.UpdatedAt = at
	return rep, nil
}

func affectedRanges(ranges []domain.TimeRange, target domain.TimeRange) []domain.TimeRange {
	out := []domain.TimeRange{}
	for _, r := range ranges {
		if r.Overlaps(target) {
			out = append(out, r)
		}
	}
	return out
}

func replaceSegment(p *domain.Project, cand domain.Segment, at time.Time) {
	for i := range p.Transcript.Segments {
		if p.Transcript.Segments[i].ID != cand.ID {
			continue
		}
		old := p.Transcript.Segments[i]
		cand.Speaker, cand.Overlap, cand.OverlapOf = old.Speaker, old.Overlap, old.OverlapOf
		cand.EditedAt = at
		p.Transcript.Segments[i] = cand
		return
	}
}
