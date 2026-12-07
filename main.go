package main

import (
	"fmt"
	"log"
	"strings"
)

func main() {
	src := DefaultMock()
	prov := NewProvenance()

	// 登记查询：每个将进入结论的数字都先有一次查询。
	qOnline, _, err := prov.Exec(src, "sum_amount", Filter{"channel": "online"})
	must(err)
	qOffline, _, err := prov.Exec(src, "sum_amount", Filter{"channel": "offline"})
	must(err)
	qWest, _, err := prov.Exec(src, "sum_amount", Filter{"region": "west"}) // 边界：空结果
	must(err)
	qNorth, _, err := prov.Exec(src, "count", Filter{"region": "north"})
	must(err)

	// 组句：引用片段 + 数字槽位。
	s1 := NewSentence("s1",
		"quote:线上渠道表现强劲，",
		"合计销售额为 ", "slot:"+qOnline.ID, " 元。",
	)
	s2 := NewSentence("s2",
		"线下渠道合计销售额为 ", "slot:"+qOffline.ID, " 元。",
	)
	s3 := NewSentence("s3",
		"西部地区销售额为 ", "slot:"+qWest.ID, "。",
	)
	s4 := NewSentence("s4",
		"quote:北部区域样本有限，",
		"共 ", "slot:"+qNorth.ID, " 笔记录。",
	)

	sents := []Sentence{s1, s2, s3, s4}
	for i := range sents {
		must(sents[i].Fill(src, prov))
	}

	// 改写：引用片段逐字保留，数字重新取数，空白不补。
	reword := func(t string) string { return strings.ReplaceAll(t, "合计销售额", "销售总额") }
	r1, err := sents[0].Rewrite(src, prov, reword)
	must(err)
	r3, err := sents[2].Rewrite(src, prov, reword)
	must(err)
	sents = append(sents, r1, r3)

	// 筛选变化：只让依赖该筛选键的表述过期。
	stale := InvalidateOnFilterChange(sents, prov, []string{"channel"})
	fmt.Println("stale:", strings.Join(stale, ", "))
	for _, s := range sents {
		fmt.Printf("[%s] stale=%v %s\n", s.ID, s.Stale, s.Render())
	}

	// 落盘可回查副本。
	rep := BuildReport(sents, prov)
	must(WriteReport("artifacts/report.json", rep))
	fmt.Println("report written to artifacts/report.json")
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
