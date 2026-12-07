package coverchain

import (
	"path/filepath"
	"reflect"
	"testing"
)

func loadFixtureProject(t *testing.T) *Project {
	t.Helper()
	dataDir := filepath.Join("..", "..", "testdata", "project")
	project, err := LoadProject(dataDir)
	if err != nil {
		t.Fatalf("LoadProject: %v", err)
	}
	return project
}

func analyzeFixture(t *testing.T) *Bundle {
	t.Helper()
	bundle, err := Analyze(loadFixtureProject(t), DefaultGeneratedAt)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	return bundle
}

func TestFixtureCountsAndMetrics(t *testing.T) {
	m := analyzeFixture(t).Metrics

	if m.ItemCount != 36 {
		t.Errorf("ItemCount = %d, want 36", m.ItemCount)
	}
	if m.LinkCount != 33 {
		t.Errorf("LinkCount = %d, want 33", m.LinkCount)
	}
	if m.FindingCount != 9 {
		t.Errorf("FindingCount = %d, want 9", m.FindingCount)
	}
	wantIssueCounts := map[string]int{
		"broken_link":                1,
		"conflict_cycle":             1,
		"conflict_duplicate_link":    1,
		"conflict_reversed_link":     1,
		"exemption_missing_basis":    1,
		"exemption_unknown_evidence": 1,
		"orphan_item":                3,
	}
	if !reflect.DeepEqual(m.IssueCounts, wantIssueCounts) {
		t.Errorf("IssueCounts = %#v, want %#v", m.IssueCounts, wantIssueCounts)
	}

	checks := map[string]int{
		"OrphanItemCount":                  m.OrphanItemCount,
		"OrphanComponentCount":             m.OrphanComponentCount,
		"BrokenLinkCount":                  m.BrokenLinkCount,
		"ConflictCount":                    m.ConflictCount,
		"ExemptionTotal":                   m.ExemptionTotal,
		"ExemptionValid":                   m.ExemptionValid,
		"ExemptionCredited":                m.ExemptionCredited,
		"ExemptionInvalid":                 m.ExemptionInvalid,
		"RootCount":                        m.RootCount,
		"RawCompletedDownstreamItems":      m.RawCompletedDownstreamItems,
		"EffectiveTraceableCompletedItems": m.EffectiveTraceableCompletedItems,
		"StaleCompletedUnderWithdrawal":    m.StaleCompletedUnderWithdrawal,
		"PausedUnfinishedChainCount":       m.PausedUnfinishedChainCount,
		"StaleFullyCompletedChainCount":    m.StaleFullyCompletedChainCount,
		"CoveredRootCount":                 m.CoveredRootCount,
		"ExemptedRootCount":                m.ExemptedRootCount,
	}
	want := map[string]int{
		"OrphanItemCount": 3, "OrphanComponentCount": 1, "BrokenLinkCount": 1,
		"ConflictCount": 3, "ExemptionTotal": 2, "ExemptionValid": 1,
		"ExemptionCredited": 1, "ExemptionInvalid": 1, "RootCount": 6,
		"RawCompletedDownstreamItems": 23, "EffectiveTraceableCompletedItems": 14,
		"StaleCompletedUnderWithdrawal": 6, "PausedUnfinishedChainCount": 2,
		"StaleFullyCompletedChainCount": 2, "CoveredRootCount": 2, "ExemptedRootCount": 1,
	}
	for name, got := range checks {
		if got != want[name] {
			t.Errorf("%s = %d, want %d", name, got, want[name])
		}
	}
	if m.CoveragePercent != 33.3 {
		t.Errorf("CoveragePercent = %v, want 33.3", m.CoveragePercent)
	}
	if m.AdjustedCoveragePercent != 50 {
		t.Errorf("AdjustedCoveragePercent = %v, want 50", m.AdjustedCoveragePercent)
	}
	wantStates := map[string]int{
		"approximate": 1, "conflicted": 1, "covered": 2,
		"partial": 1, "withdrawn_exempted": 1,
	}
	if !reflect.DeepEqual(m.StateCounts, wantStates) {
		t.Errorf("StateCounts = %#v, want %#v", m.StateCounts, wantStates)
	}
}

func TestFixtureFindingOrderAndMessages(t *testing.T) {
	bundle := analyzeFixture(t)
	gotCodes := make([]string, 0, len(bundle.Findings))
	for _, finding := range bundle.Findings {
		gotCodes = append(gotCodes, finding.Code)
	}
	wantCodes := []string{
		"broken_link",
		"conflict_cycle",
		"conflict_duplicate_link",
		"conflict_reversed_link",
		"exemption_missing_basis",
		"exemption_unknown_evidence",
		"orphan_item", "orphan_item", "orphan_item",
	}
	if !reflect.DeepEqual(gotCodes, wantCodes) {
		t.Fatalf("finding code order = %v, want %v", gotCodes, wantCodes)
	}

	byCode := map[string]Finding{}
	for _, finding := range bundle.Findings {
		byCode[finding.Code] = finding
	}
	checks := []struct {
		code    string
		wantMsg string
	}{
		{"broken_link", "链接 L-C3（TSK-SEARCH-INDEX -> TST-SEARCH-INDEX）失效：稳定标识 TST-SEARCH-INDEX 不存在"},
		{"conflict_cycle", "稳定标识链接成环：REQ-CYCLE-B -> REQ-CYCLE-A（闭合边 L-E2），环上节点 [REQ-CYCLE-A, REQ-CYCLE-B]，环上链接 [L-E1, L-E2]；闭合边不参与传播"},
		{"conflict_duplicate_link", "端点 REQ-SEARCH -> DSN-SEARCH-INDEX 上的链接 L-C1, L-C6 关系冲突（derives/supersedes）；保留文件中首条 L-C1 为基准，其余不参与传播"},
		{"conflict_reversed_link", "链接 L-C7 阶段方向冲突：TST-SEARCH-QUERY(test) -> TSK-SEARCH-QUERY(task) 不符合 verifies 正向阶段顺序"},
		{"exemption_missing_basis", "豁免 EXM-20261208-002 未写明剩余覆盖依据 remainingCoverageBasis，不能作为覆盖抵补"},
		{"exemption_unknown_evidence", "豁免 EXM-20261208-002 的证据稳定标识 TST-SEARCH-INDEX-ALT 不存在"},
	}
	for _, check := range checks {
		finding := byCode[check.code]
		if finding.Message != check.wantMsg {
			t.Errorf("%s message:\n got %q\nwant %q", check.code, finding.Message, check.wantMsg)
		}
	}
}
