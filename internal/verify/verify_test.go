package verify

import (
	"testing"

	"drawingqa/internal/mockstore"
)

func newTestVerifier(t *testing.T) *Verifier {
	t.Helper()
	s, err := mockstore.Open("../../data/mock")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return New(s)
}

func verdictByQA(vs []QAVerdict) map[string]QAVerdict {
	out := map[string]QAVerdict{}
	for _, v := range vs {
		out[v.QA.ID] = v
	}
	return out
}

func TestReplacedDrawingInvalidatesRelatedQA(t *testing.T) {
	v := newTestVerifier(t)
	got := verdictByQA(v.VerifyAll())

	qa01 := got["QA-01"]
	if qa01.Status != StatusInvalid {
		t.Fatalf("QA-01 状态 = %s, 期望失效", qa01.Status)
	}
	if len(qa01.Citations[0].SimilarHits) == 0 {
		t.Fatal("失效引用应并列追溯 R2 的相似标注")
	}
	if qa01.Citations[0].CodeLoc == "" {
		t.Fatal("判定结论必须带代码定位")
	}

	// 电气图替换只失效电气问答，结构问答不受影响。
	if got["QA-03"].Status != StatusValid {
		t.Fatalf("QA-03 状态 = %s, 替换图纸不应波及无关问答", got["QA-03"].Status)
	}
	if got["QA-04"].Status != StatusInvalid {
		t.Fatalf("QA-04 状态 = %s, 期望失效", got["QA-04"].Status)
	}
}

func TestCurrentRevisionAccepted(t *testing.T) {
	v := newTestVerifier(t)
	got := verdictByQA(v.VerifyAll())

	qa02 := got["QA-02"]
	if qa02.Status != StatusValid {
		t.Fatalf("QA-02 状态 = %s, 期望可采信: %v", qa02.Status, qa02.Reasons)
	}
	if qa02.Citations[0].Matched == nil {
		t.Fatal("可采信引用必须回链到命中的现行标注")
	}
}

func TestCrossDisciplineRejected(t *testing.T) {
	v := newTestVerifier(t)
	got := verdictByQA(v.VerifyAll())

	qa05 := got["QA-05"]
	if qa05.Status != StatusInvalid {
		t.Fatalf("QA-05 状态 = %s, 期望失效", qa05.Status)
	}
	found := false
	for _, r := range qa05.Reasons {
		if contains(r, "专业交叉过滤失败") {
			found = true
		}
	}
	if !found {
		t.Fatalf("跨专业引用原因缺失: %v", qa05.Reasons)
	}
}

func TestCoordinateDriftIsStale(t *testing.T) {
	v := newTestVerifier(t)
	got := verdictByQA(v.VerifyAll())

	qa06 := got["QA-06"]
	if qa06.Status != StatusStale {
		t.Fatalf("QA-06 状态 = %s, 期望证据过期", qa06.Status)
	}
	if qa06.Citations[0].Matched != nil {
		t.Fatal("坐标漂移时不应命中标注")
	}
	if len(qa06.Citations[0].SimilarHits) == 0 {
		t.Fatal("应追溯到同专业相似文字的现行标注")
	}
}

func TestQueryRejectsCrossScopeReuse(t *testing.T) {
	v := newTestVerifier(t)
	q := v.Query("P-2026-018", "建筑", "A-101", "R2")
	if len(q.Accepted) != 2 {
		t.Fatalf("采纳数 = %d, 期望 2", len(q.Accepted))
	}
	if len(q.Rejected) == 0 {
		t.Fatal("同图号的 R1 旧标注必须作为跨修订复用被拒绝")
	}
	for _, r := range q.Rejected {
		if r.CodeLoc == "" {
			t.Fatal("拒绝记录必须带代码定位")
		}
	}

	if q := v.Query("P-OTHER", "建筑", "A-101", "R2"); len(q.Accepted) != 0 {
		t.Fatal("跨项目查询必须零采纳")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return s == "" && sub == ""
}
