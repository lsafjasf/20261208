package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setup(t *testing.T) (*MockSource, *Provenance, map[string]Query) {
	t.Helper()
	src := DefaultMock()
	prov := NewProvenance()
	qs := map[string]Query{}
	for _, spec := range []struct {
		name, metric string
		filters      Filter
	}{
		{"online", "sum_amount", Filter{"channel": "online"}},
		{"offline", "sum_amount", Filter{"channel": "offline"}},
		{"west", "sum_amount", Filter{"region": "west"}},
	} {
		q, _, err := prov.Exec(src, spec.metric, spec.filters)
		if err != nil {
			t.Fatal(err)
		}
		qs[spec.name] = q
	}
	return src, prov, qs
}

func TestSlotValueComesFromQuery(t *testing.T) {
	src, prov, qs := setup(t)
	s := NewSentence("s", "线上合计 ", "slot:"+qs["online"].ID, " 元")
	if err := s.Fill(src, prov); err != nil {
		t.Fatal(err)
	}
	res, ok := prov.Lookup(qs["online"].ID)
	if !ok {
		t.Fatal("query not logged")
	}
	// 槽位数字必须与一次真实查询的返回值一致。
	if s.Parts[1].Value == nil || *s.Parts[1].Value != *res.Value {
		t.Fatalf("slot value %v does not trace to query result %v", s.Parts[1].Value, res.Value)
	}
}

func TestRewriteKeepsQuotesAndRequeries(t *testing.T) {
	src, prov, qs := setup(t)
	s := NewSentence("s", "quote:引用原文保留，", "合计 ", "slot:"+qs["online"].ID)
	if err := s.Fill(src, prov); err != nil {
		t.Fatal(err)
	}
	before := len(prov.Entries())
	r, err := s.Rewrite(src, prov, func(text string) string { return strings.ReplaceAll(text, "合计", "总计") })
	if err != nil {
		t.Fatal(err)
	}
	if r.Parts[0].Kind != PartQuote || r.Parts[0].Text != "引用原文保留，" {
		t.Fatalf("quote not preserved verbatim: %+v", r.Parts[0])
	}
	if r.Parts[1].Text != "总计 " {
		t.Fatalf("literal not reworded: %q", r.Parts[1].Text)
	}
	if len(prov.Entries()) != before+1 {
		t.Fatalf("rewrite must re-query numbers, entries %d -> %d", before, len(prov.Entries()))
	}
	if r.Parts[2].Value == nil {
		t.Fatal("rewritten slot lost its re-queried value")
	}
}

func TestEmptyResultStaysBlank(t *testing.T) {
	src, prov, qs := setup(t)
	s := NewSentence("s", "西部销售额 ", "slot:"+qs["west"].ID)
	if err := s.Fill(src, prov); err != nil {
		t.Fatal(err)
	}
	if s.Parts[1].Value != nil {
		t.Fatal("empty result must not be filled")
	}
	r, err := s.Rewrite(src, prov, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Parts[1].Value != nil {
		t.Fatal("rewrite must not fill blank from summary")
	}
	if !strings.Contains(r.Render(), "〔无数据〕") {
		t.Fatalf("blank should render as placeholder, got %q", r.Render())
	}
}

func TestZeroIsARealValue(t *testing.T) {
	src, prov, qs := setup(t)
	s := NewSentence("s", "slot:"+qs["offline"].ID)
	if err := s.Fill(src, prov); err != nil {
		t.Fatal(err)
	}
	if s.Parts[0].Value == nil || *s.Parts[0].Value != 0 {
		t.Fatalf("real zero must be kept, got %v", s.Parts[0].Value)
	}
}

func TestInvalidateOnlyAffectedSentences(t *testing.T) {
	src, prov, qs := setup(t)
	s1 := NewSentence("s1", "slot:"+qs["online"].ID)
	s2 := NewSentence("s2", "slot:"+qs["west"].ID)
	sents := []Sentence{s1, s2}
	for i := range sents {
		if err := sents[i].Fill(src, prov); err != nil {
			t.Fatal(err)
		}
	}
	stale := InvalidateOnFilterChange(sents, prov, []string{"channel"})
	if len(stale) != 1 || stale[0] != "s1" {
		t.Fatalf("only channel-dependent sentence should expire, got %v", stale)
	}
	if sents[1].Stale {
		t.Fatal("region-filtered sentence must stay valid")
	}
}

func TestReportTracesEveryNumber(t *testing.T) {
	src, prov, qs := setup(t)
	s := NewSentence("s1", "quote:引用，", "slot:"+qs["online"].ID)
	if err := s.Fill(src, prov); err != nil {
		t.Fatal(err)
	}
	rep := BuildReport([]Sentence{s}, prov)
	path := filepath.Join(t.TempDir(), "report.json")
	if err := WriteReport(path, rep); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got Report
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Sentences) != 1 || len(got.Sentences[0].Slots) != 1 {
		t.Fatalf("report missing slot copy: %s", data)
	}
	slot := got.Sentences[0].Slots[0]
	if !slot.Returned || slot.Value == nil {
		t.Fatal("slot value missing in report")
	}
	found := false
	for _, e := range got.Queries {
		if e.Query.ID == slot.QueryID && e.Value != nil && *e.Value == *slot.Value {
			found = true
		}
	}
	if !found {
		t.Fatal("slot number does not trace to a logged query")
	}
	if len(got.Sentences[0].Quotes) != 1 || got.Sentences[0].Quotes[0] != "引用，" {
		t.Fatal("original quote missing in report")
	}
}
