package mockstore

import "testing"

const testDataDir = "../../data/mock"

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(testDataDir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return s
}

func TestStoreReplayOldRevision(t *testing.T) {
	s := openTestStore(t)
	got, err := s.Replay("P-2026-018", "建筑", "A-101", "R1")
	if err != nil {
		t.Fatalf("Replay R1: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("R1 标注数 = %d, 期望 2", len(got))
	}
	if got[0].Coord.X != 12000 || got[0].Coord.Y != 8000 {
		t.Fatalf("旧坐标 = %+v, 期望 (12000,8000)", got[0].Coord)
	}
}

func TestProjectIsolation(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.Replay("P-OTHER", "建筑", "A-101", "R1"); err == nil {
		t.Fatal("跨项目回放应当被拒绝")
	}
}

func TestFilterRequiresExactTuple(t *testing.T) {
	s := openTestStore(t)

	got, err := s.Filter("建筑", "A-101", "R2")
	if err != nil {
		t.Fatalf("Filter R2: %v", err)
	}
	if len(got) != 2 || got[0].Revision != "R2" {
		t.Fatalf("过滤结果异常: %+v", got)
	}

	// 图号近似但不存在：A101 不能匹配 A-101。
	if _, err := s.Filter("建筑", "A101", "R2"); err == nil {
		t.Fatal("近似图号匹配必须失败，不能复用答复")
	}

	// 专业与图号不匹配：拿结构专业过滤建筑图号必须为空/报错路径外的零命中。
	wrong, err := s.Replay("P-2026-018", "结构", "A-101", "R2")
	if err == nil && len(wrong) != 0 {
		t.Fatalf("跨专业回放不应返回标注, 得到 %d 条", len(wrong))
	}
}

func TestSimilarityKey(t *testing.T) {
	cases := map[string]string{
		"防火门1 乙级，宽 1000mm": "防火门1 乙级，宽",
		"配电箱1 进线 63A":      "配电箱1 进线",
		"无数字文字":            "无数字文字",
	}
	for in, want := range cases {
		if got := SimilarityKey(in); got != want {
			t.Fatalf("SimilarityKey(%q) = %q, 期望 %q", in, got, want)
		}
	}
}
