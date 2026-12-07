// Package timeline 负责候选时间段核对、时间坐标锁定与人工调整。
// 所有时间运算只使用 Go 标准库 time，不引入第三方时间库。
package timeline

import (
	"fmt"
	"time"

	"classroom/internal/domain"
)

// ValidateCandidates 用标准库 time.Duration 核对候选时间段：
// 起止非负、起早于止、不超出音频总长，且两两不重叠。
func ValidateCandidates(ranges []domain.TimeRange, audioDurationMS int64) error {
	audioLen := time.Duration(audioDurationMS) * time.Millisecond
	for i, r := range ranges {
		start := r.Start()
		end := r.End()
		if start < 0 || end < 0 {
			return fmt.Errorf("候选段 %s 时间不能为负", r.ID)
		}
		if start >= end {
			return fmt.Errorf("候选段 %s 起点必须早于终点(%s >= %s)", r.ID, start, end)
		}
		if end > audioLen {
			return fmt.Errorf("候选段 %s 终点 %s 超出音频总长 %s", r.ID, end, audioLen)
		}
		if err := checkDeclaredOverlaps(ranges, i); err != nil {
			return err
		}
	}
	return nil
}

// checkDeclaredOverlaps 两两核对：只有双方都显式声明的重叠发言才放行。
func checkDeclaredOverlaps(ranges []domain.TimeRange, i int) error {
	r := ranges[i]
	for j := 0; j < i; j++ {
		other := ranges[j]
		if !r.Overlaps(other) {
			continue
		}
		if r.Overlap && r.OverlapOf == other.ID && other.Overlap && other.OverlapOf == r.ID {
			continue
		}
		return fmt.Errorf("候选段 %s 与 %s 出现未声明的重叠", r.ID, other.ID)
	}
	return nil
}

// Lock 核对通过后把候选时间段写成锁定时间坐标。
// 锁定后重转写只能在这些坐标内替换文本，不能挪动边界。
func Lock(p *domain.Project, candidates []domain.TimeRange, at time.Time) error {
	if err := ValidateCandidates(candidates, p.Audio.DurationMS); err != nil {
		return err
	}
	locked := make([]domain.TimeRange, len(candidates))
	copy(locked, candidates)
	p.Timeline = domain.Timeline{Locked: true, At: at, Ranges: locked}
	p.UpdatedAt = at
	p.Events = append(p.Events, domain.Event{
		At: at, Kind: "timeline.locked",
		Detail: fmt.Sprintf("锁定 %d 个时间坐标", len(locked)),
	})
	return nil
}

// AdjustSegment 人工调整发言起止点。调整仍走标准库核对，
// 并把新旧边界写入 Adjustment 留痕，同时同步对应的锁定坐标。
func AdjustSegment(p *domain.Project, segmentID string, newStartMS, newEndMS int64, at time.Time, reason string) error {
	if !p.Timeline.Locked {
		return fmt.Errorf("时间坐标尚未锁定，不能做人工调整")
	}
	idx := -1
	for i := range p.Transcript.Segments {
		if p.Transcript.Segments[i].ID == segmentID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("找不到发言段 %s", segmentID)
	}
	seg := p.Transcript.Segments[idx]
	newRange := domain.TimeRange{ID: seg.ID, StartMS: newStartMS, EndMS: newEndMS}
	if err := ValidateCandidates([]domain.TimeRange{newRange}, p.Audio.DurationMS); err != nil {
		return err
	}
	if err := checkNeighbors(p.Transcript.Segments, idx, newRange); err != nil {
		return err
	}
	p.Transcript.Adjustments = append(p.Transcript.Adjustments, domain.Adjustment{
		SegmentID: segmentID,
		OldStart:  seg.StartMS, OldEnd: seg.EndMS,
		NewStart: newStartMS, NewEnd: newEndMS,
		At: at, Reason: reason,
	})
	seg.StartMS, seg.EndMS = newStartMS, newEndMS
	seg.EditedAt = at
	p.Transcript.Segments[idx] = seg
	syncLockedRange(p, segmentID, newStartMS, newEndMS)
	p.UpdatedAt = at
	p.Events = append(p.Events, domain.Event{
		At: at, Kind: "segment.adjusted", Detail: segmentID,
	})
	return nil
}

func checkNeighbors(segs []domain.Segment, idx int, r domain.TimeRange) error {
	if idx > 0 {
		prev := segs[idx-1]
		if r.StartMS < prev.EndMS && !declaredSegmentOverlap(segs[idx], prev) {
			return fmt.Errorf("调整后与上一段 %s 重叠", prev.ID)
		}
	}
	if idx+1 < len(segs) {
		next := segs[idx+1]
		if next.StartMS < r.EndMS && !declaredSegmentOverlap(segs[idx], next) {
			return fmt.Errorf("调整后与下一段 %s 重叠", next.ID)
		}
	}
	return nil
}

func declaredSegmentOverlap(a, b domain.Segment) bool {
	return a.Overlap && a.OverlapOf == b.ID || b.Overlap && b.OverlapOf == a.ID
}

func syncLockedRange(p *domain.Project, segmentID string, startMS, endMS int64) {
	for i := range p.Timeline.Ranges {
		if p.Timeline.Ranges[i].ID == segmentID {
			p.Timeline.Ranges[i].StartMS = startMS
			p.Timeline.Ranges[i].EndMS = endMS
			return
		}
	}
}
