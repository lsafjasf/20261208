package matrix

import (
	"testing"

	"litcompare/internal/domain"
)

func paper(id string) domain.Paper {
	return domain.Paper{PaperID: id, Title: "论文-" + id}
}

func evidence(id, objectRaw, methodRaw, direction, conclusion string, n int) domain.Evidence {
	return domain.Evidence{
		EvidenceID: id,
		SnippetID:  id + "-S",
		ObjectRaw:  objectRaw,
		MethodRaw:  methodRaw,
		Direction:  direction,
		Conclusion: conclusion,
		SampleConditions: domain.SampleConditions{
			N:          n,
			Population: "人群-" + id,
			Duration:   "12周",
		},
	}
}

func item(paperID, objectRaw, methodRaw, objectCanon, methodCanon, direction, conclusion string, n int) NormalizedEvidence {
	p := paper(paperID)
	return NormalizedEvidence{
		Paper:           p,
		Evidence:        evidence(paperID+"-E", objectRaw, methodRaw, direction, conclusion, n),
		ObjectCanonical: objectCanon,
		MethodCanonical: methodCanon,
	}
}

func TestBuildDetectsConflictAndKeepsRawConditions(t *testing.T) {
	items := []NormalizedEvidence{
		item("P1", "高血压患者", "RCT", "高血压患者", "随机对照试验",
			domain.DirectionPositive, "显著改善血压", 240),
		item("P2", "高血压人群", "随机双盲对照试验", "高血压患者", "随机对照试验",
			domain.DirectionNegative, "无显著获益", 312),
		item("P3", "T2DM患者", "队列研究", "2型糖尿病患者", "队列研究",
			domain.DirectionPositive, "缓解率提高", 455),
	}

	m := Build(items)
	if len(m.Cells) != 2 {
		t.Fatalf("单元数 = %d，期望 2", len(m.Cells))
	}

	conflicts := m.ConflictCells()
	if len(conflicts) != 1 {
		t.Fatalf("冲突单元数 = %d，期望 1", len(conflicts))
	}
	cell := conflicts[0]
	if cell.Key != "高血压患者" {
		t.Fatalf("冲突单元键 = %q", cell.Key)
	}
	if len(cell.Entries) != 2 {
		t.Fatalf("冲突单元条目数 = %d，期望 2", len(cell.Entries))
	}
	wantVariants := map[string]bool{"高血压患者": true, "高血压人群": true}
	for _, raw := range cell.ObjectRawVariants {
		if !wantVariants[raw] {
			t.Fatalf("意外的对象原始写法 %q", raw)
		}
	}

	gotN := map[string]int{}
	gotConclusion := map[string]string{}
	for _, entry := range cell.Entries {
		gotN[entry.PaperID] = entry.SampleConditions.N
		gotConclusion[entry.PaperID] = entry.Conclusion
	}
	if gotN["P1"] != 240 || gotN["P2"] != 312 {
		t.Fatalf("样本条件未原样保留: %v", gotN)
	}
	if gotConclusion["P1"] != "显著改善血压" || gotConclusion["P2"] != "无显著获益" {
		t.Fatalf("原结论被改写: %v", gotConclusion)
	}
}

func TestBuildClassifiesConsistentAndSingle(t *testing.T) {
	items := []NormalizedEvidence{
		item("P1", "A", "M", "A", "M", domain.DirectionPositive, "c1", 10),
		item("P2", "A2", "M2", "A", "M", domain.DirectionPositive, "c2", 20),
		item("P3", "B", "N", "B", "N", domain.DirectionNeutral, "c3", 30),
	}
	m := Build(items)
	status := map[string]string{}
	for _, cell := range m.Cells {
		status[cell.Key] = cell.Status
	}
	if status["A"] != StatusConsistent {
		t.Fatalf("A 状态 = %q，期望 consistent", status["A"])
	}
	if status["B"] != StatusSingle {
		t.Fatalf("B 状态 = %q，期望 single", status["B"])
	}
	if len(m.ConflictCells()) != 0 {
		t.Fatal("同方向证据不应判定为冲突")
	}
}
