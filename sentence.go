package main

import (
	"fmt"
	"strconv"
	"strings"
)

// PartKind 区分句子片段类型。
type PartKind string

const (
	PartLiteral PartKind = "literal" // 普通文字
	PartQuote   PartKind = "quote"   // 引用片段：改写时逐字保留
	PartSlot    PartKind = "slot"    // 数字槽位：只能由一次查询填值
)

// Part 是句子的一个片段。Slot 片段绑定查询 ID，
// 其数字只能来自该查询的执行结果，不允许模型顺手补齐。
type Part struct {
	Kind    PartKind `json:"kind"`
	Text    string   `json:"text,omitempty"`
	QueryID string   `json:"queryId,omitempty"`
	Value   *float64 `json:"value"`
}

// Sentence 由片段序列组成，并记录它依赖的筛选键。
type Sentence struct {
	ID    string `json:"id"`
	Parts []Part `json:"parts"`
	Stale bool   `json:"stale"`
}

// NewSentence 构造句子。slotSpec 形如 "slot:q3"，quote 形如 "quote:原文"。
func NewSentence(id string, specs ...string) Sentence {
	s := Sentence{ID: id}
	for _, sp := range specs {
		switch {
		case strings.HasPrefix(sp, "slot:"):
			s.Parts = append(s.Parts, Part{Kind: PartSlot, QueryID: strings.TrimPrefix(sp, "slot:")})
		case strings.HasPrefix(sp, "quote:"):
			s.Parts = append(s.Parts, Part{Kind: PartQuote, Text: strings.TrimPrefix(sp, "quote:")})
		default:
			s.Parts = append(s.Parts, Part{Kind: PartLiteral, Text: sp})
		}
	}
	return s
}

// Fill 对每个槽位重新取数：按槽位绑定的查询 ID 找到查询定义，
// 重新执行并把返回值写入槽位。未返回值的槽位保持空白。
func (s *Sentence) Fill(src Source, prov *Provenance) error {
	for i, p := range s.Parts {
		if p.Kind != PartSlot {
			continue
		}
		prev, ok := prov.Lookup(p.QueryID)
		if !ok {
			return fmt.Errorf("sentence %s: slot references unknown query %s", s.ID, p.QueryID)
		}
		_, res, err := prov.Exec(src, prev.Query.Metric, prev.Query.Filters)
		if err != nil {
			return fmt.Errorf("sentence %s: refill %s: %w", s.ID, p.QueryID, err)
		}
		s.Parts[i].Value = res.Value
	}
	return nil
}

// Rewrite 生成改写句：引用片段逐字保留，数字槽位重新取数，
// 未返回值的空白保持空白，不由摘要或推断填补。
func (s Sentence) Rewrite(src Source, prov *Provenance, reword func(string) string) (Sentence, error) {
	out := Sentence{ID: s.ID + "-r"}
	for _, p := range s.Parts {
		switch p.Kind {
		case PartQuote:
			out.Parts = append(out.Parts, p) // 引用片段原样保留
		case PartLiteral:
			np := p
			if reword != nil {
				np.Text = reword(p.Text)
			}
			out.Parts = append(out.Parts, np)
		case PartSlot:
			prev, ok := prov.Lookup(p.QueryID)
			if !ok {
				return Sentence{}, fmt.Errorf("sentence %s: slot references unknown query %s", s.ID, p.QueryID)
			}
			_, res, err := prov.Exec(src, prev.Query.Metric, prev.Query.Filters)
			if err != nil {
				return Sentence{}, fmt.Errorf("sentence %s: refill %s: %w", s.ID, p.QueryID, err)
			}
			out.Parts = append(out.Parts, Part{Kind: PartSlot, QueryID: p.QueryID, Value: res.Value})
		}
	}
	return out, nil
}

// Render 渲染句子文本。空槽位渲染为占位空白，绝不编造数字。
func (s Sentence) Render() string {
	var b strings.Builder
	for _, p := range s.Parts {
		switch p.Kind {
		case PartSlot:
			if p.Value == nil {
				b.WriteString("〔无数据〕")
			} else {
				b.WriteString(strconv.FormatFloat(*p.Value, 'f', -1, 64))
			}
		default:
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

// FilterKeys 汇总句子全部槽位查询依赖的筛选键。
func (s Sentence) FilterKeys(prov *Provenance) map[string]bool {
	keys := map[string]bool{}
	for _, p := range s.Parts {
		if p.Kind != PartSlot {
			continue
		}
		if r, ok := prov.Lookup(p.QueryID); ok {
			for _, k := range r.Query.FilterKeys() {
				keys[k] = true
			}
		}
	}
	return keys
}
