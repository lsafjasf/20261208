package main

import (
	"encoding/json"
	"os"
	"sort"
	"time"
)

// SlotReport 是句子中一个数字槽位的可回查副本：
// 数字、绑定查询、以及该查询的筛选条件。
type SlotReport struct {
	QueryID  string   `json:"queryId"`
	Value    *float64 `json:"value"`
	Returned bool     `json:"returned"`
	Metric   string   `json:"metric,omitempty"`
	Filters  Filter   `json:"filters,omitempty"`
}

// SentenceReport 记录一句结论的渲染文本、原句片段与数字出处。
type SentenceReport struct {
	ID         string       `json:"id"`
	Text       string       `json:"text"`
	Stale      bool         `json:"stale"`
	FilterKeys []string     `json:"filterKeys"`
	Quotes     []string     `json:"quotes,omitempty"`
	Slots      []SlotReport `json:"slots,omitempty"`
}

// Report 是最终落盘的可回查副本。
type Report struct {
	GeneratedAt time.Time        `json:"generatedAt"`
	Sentences   []SentenceReport `json:"sentences"`
	Queries     []Result         `json:"queries"`
}

// BuildReport 汇总句子与溯源日志。每个进入报告的数字
// 都能通过 Queries 中的记录回查到一次真实查询。
func BuildReport(sents []Sentence, prov *Provenance) Report {
	rep := Report{GeneratedAt: time.Now(), Queries: prov.Entries()}
	for _, s := range sents {
		sr := SentenceReport{ID: s.ID, Text: s.Render(), Stale: s.Stale}
		for k := range s.FilterKeys(prov) {
			sr.FilterKeys = append(sr.FilterKeys, k)
		}
		sort.Strings(sr.FilterKeys)
		for _, p := range s.Parts {
			switch p.Kind {
			case PartQuote:
				sr.Quotes = append(sr.Quotes, p.Text)
			case PartSlot:
				slot := SlotReport{QueryID: p.QueryID, Value: p.Value, Returned: p.Value != nil}
				if r, ok := prov.Lookup(p.QueryID); ok {
					slot.Metric = r.Query.Metric
					slot.Filters = r.Query.Filters
				}
				sr.Slots = append(sr.Slots, slot)
			}
		}
		rep.Sentences = append(rep.Sentences, sr)
	}
	return rep
}

// WriteReport 将报告以 JSON 落盘，形成可回查副本。
func WriteReport(path string, rep Report) error {
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
