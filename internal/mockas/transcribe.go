// Package mockas 用本地固定夹具模拟自动转写与自动摘要，
// 不发起任何网络请求；重叠发言也由本地 mock 先行安排。
package mockas

import (
	"fmt"

	"classroom/internal/domain"
)

type Transcriber struct {
	texts       map[string]string
	overlapWith map[string]string
}

func NewTranscriber() *Transcriber {
	return &Transcriber{
		texts: map[string]string{
			"s1": "上节课我们讲了函数的定义，今天先复习一下。",
			"s2": "那函数和过程到底有什么区别？谁来说一下。",
			"s3": "区别在于函数有返回值，过程没有返回值。",
			"s4": "好，接下来我们切换到递归这个新概念。",
			"s5": "递归就是函数直接或间接调用自身，谁能举个例子？",
			"s6": "比如阶乘 n 的阶乘可以写成 n 乘以 n 减一的阶乘。",
		},
		// s3 与 s2 在时间上交叠，先借本地 mock 安排重叠发言。
		overlapWith: map[string]string{"s3": "s2"},
	}
}

// InitialTranscript 按锁定的时间坐标生成首轮 mock 转写。
func (t *Transcriber) InitialTranscript(ranges []domain.TimeRange) []domain.Segment {
	segs := make([]domain.Segment, 0, len(ranges))
	for _, r := range ranges {
		seg := domain.Segment{
			ID: r.ID, Speaker: "讲师", StartMS: r.StartMS, EndMS: r.EndMS,
			Text: t.texts[r.ID], Revision: 1,
		}
		if other, ok := t.overlapWith[r.ID]; ok {
			seg.Overlap, seg.OverlapOf = true, other
		}
		segs = append(segs, seg)
	}
	return segs
}

// Retranscribe 只重转写受影响的时间区间，返回新段候选。
// 真实实现里这里会只上传受影响音频；mock 通过 scenario 模拟结果。
func (t *Transcriber) Retranscribe(affected []domain.TimeRange, scenario string) ([]domain.Segment, error) {
	out := make([]domain.Segment, 0, len(affected))
	for idx, r := range affected {
		text, ok := t.texts[r.ID]
		if !ok {
			return nil, fmt.Errorf("mock 缺少段 %s 的夹具", r.ID)
		}
		seg := domain.Segment{
			ID: r.ID, Speaker: "讲师", StartMS: r.StartMS, EndMS: r.EndMS,
			Text: text, Revision: 2,
		}
		seg = applyScenario(seg, r, scenario, idx)
		if other, ok := t.overlapWith[r.ID]; ok {
			seg.Overlap, seg.OverlapOf = true, other
		}
		out = append(out, seg)
	}
	return out, nil
}

func applyScenario(seg domain.Segment, r domain.TimeRange, scenario string, idx int) domain.Segment {
	switch scenario {
	case "boundary_shift":
		// 只有第一段发生相邻发言边界变化，其余段仅文本更新，
		// 用来验证“边界拦截、文本照常替换”的分流。
		if idx == 0 {
			seg.EndMS = r.EndMS + 800
		}
	case "text_only":
		seg.Text = r.ID + " 段重转写文本：" + seg.Text
	default:
		seg.Text = seg.Text + "（重转写校对）"
	}
	return seg
}
