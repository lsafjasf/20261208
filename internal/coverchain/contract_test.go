package coverchain

import (
	"reflect"
	"testing"
)

func rootByID(bundle *Bundle, id string) *RootReport {
	for i := range bundle.Coverage.RootReports {
		if bundle.Coverage.RootReports[i].RootID == id {
			return &bundle.Coverage.RootReports[i]
		}
	}
	return nil
}

func TestFixtureRootCoverageStates(t *testing.T) {
	bundle := analyzeFixture(t)
	want := map[string]string{
		"REQ-AFTERSALE":     "covered",
		"REQ-APPROX-REPORT": "approximate",
		"REQ-CYCLE-A":       "conflicted",
		"REQ-POINTS":        "covered",
		"REQ-REFUND":        "withdrawn_exempted",
		"REQ-SEARCH":        "partial",
	}
	if len(bundle.Coverage.RootReports) != 6 {
		t.Fatalf("rootReports len = %d, want 6", len(bundle.Coverage.RootReports))
	}
	for id, state := range want {
		root := rootByID(bundle, id)
		if root == nil {
			t.Errorf("缺少根报告 %s", id)
			continue
		}
		if root.CoverageState != state {
			t.Errorf("%s coverageState = %q, want %q", id, root.CoverageState, state)
		}
	}

	search := rootByID(bundle, "REQ-SEARCH")
	wantCodes := []string{
		"broken_link", "conflict_duplicate_link", "conflict_reversed_link",
		"exemption_missing_basis", "exemption_unknown_evidence",
	}
	if !reflect.DeepEqual(search.IssueCodes, wantCodes) {
		t.Errorf("SEARCH issueCodes = %v, want %v", search.IssueCodes, wantCodes)
	}
	if !reflect.DeepEqual(search.ExemptionIDs, []string{"EXM-20261208-002"}) {
		t.Errorf("SEARCH exemptionIds = %v", search.ExemptionIDs)
	}
	if !reflect.DeepEqual(search.BrokenLinkIDs, []string{"L-C3"}) {
		t.Errorf("SEARCH brokenLinkIds = %v, want [L-C3]", search.BrokenLinkIDs)
	}
	if len(search.Paths) != 2 {
		t.Fatalf("SEARCH paths = %d, want 2", len(search.Paths))
	}
	if search.Paths[0].Verified || !reflect.DeepEqual(search.Paths[0].BrokenLinkIDs, []string{"L-C3"}) {
		t.Errorf("SEARCH path01 应未验证且挂 L-C3: %+v", search.Paths[0])
	}
	if !search.Paths[1].Verified {
		t.Errorf("SEARCH path02 应验证通过: %+v", search.Paths[1])
	}

	refund := rootByID(bundle, "REQ-REFUND")
	if refund.WithdrawalID != "WD-20261208-001" || refund.Disposition != "paused_unfinished" {
		t.Errorf("REFUND withdrawal 字段异常: %+v", refund)
	}
	if !reflect.DeepEqual(refund.ExemptionIDs, []string{"EXM-20261208-001"}) {
		t.Errorf("REFUND exemptionIds = %v", refund.ExemptionIDs)
	}
	wantStale := []string{
		"DSN-REFUND-CALC", "DSN-REFUND-CALLBACK",
		"TSK-REFUND-CALC", "TSK-REFUND-RETRY",
		"TST-REFUND-CALC", "TST-REFUND-RETRY",
	}
	if !reflect.DeepEqual(refund.StaleCompletedIDs, wantStale) {
		t.Errorf("REFUND staleCompletedIds = %v, want %v", refund.StaleCompletedIDs, wantStale)
	}
	wantPaused := []string{
		"TSK-REFUND-CALC2", "TSK-REFUND-CALLBACK",
		"TST-REFUND-CALC2", "TST-REFUND-CALLBACK",
	}
	if !reflect.DeepEqual(refund.PausedIDs, wantPaused) {
		t.Errorf("REFUND pausedIds = %v, want %v", refund.PausedIDs, wantPaused)
	}
}

func TestFixtureWithdrawalChains(t *testing.T) {
	bundle := analyzeFixture(t)
	chains := bundle.WithdrawalChains.Chains
	if len(chains) != 4 {
		t.Fatalf("chains len = %d, want 4", len(chains))
	}
	want := []struct {
		id             string
		sub            string
		disposition    string
		unfinished     []string
		effectiveFirst string
	}{
		{"WC-WD-20261208-001-01", "REQ-REFUND-S1", "stale_fully_completed", nil, "paused"},
		{"WC-WD-20261208-001-02", "REQ-REFUND-S1", "paused_unfinished",
			[]string{"TSK-REFUND-CALC2", "TST-REFUND-CALC2"}, "paused"},
		{"WC-WD-20261208-001-03", "REQ-REFUND-S2", "paused_unfinished",
			[]string{"TSK-REFUND-CALLBACK", "TST-REFUND-CALLBACK"}, "paused"},
		{"WC-WD-20261208-001-04", "REQ-REFUND-S2", "stale_fully_completed", nil, "paused"},
	}
	for i, wantChain := range want {
		chain := chains[i]
		if chain.ChainID != wantChain.id || chain.SubRequirementID != wantChain.sub {
			t.Errorf("chain[%d] id/sub = %s/%s, want %s/%s", i, chain.ChainID, chain.SubRequirementID, wantChain.id, wantChain.sub)
		}
		if chain.Disposition != wantChain.disposition {
			t.Errorf("chain %s disposition = %q", chain.ChainID, chain.Disposition)
		}
		if !reflect.DeepEqual(chain.UnfinishedIDs, wantChain.unfinished) {
			t.Errorf("chain %s unfinished = %v, want %v", chain.ChainID, chain.UnfinishedIDs, wantChain.unfinished)
		}
		if chain.Nodes[0].EffectiveState != wantChain.effectiveFirst {
			t.Errorf("chain %s root effective = %q", chain.ChainID, chain.Nodes[0].EffectiveState)
		}
	}

	chain01 := chains[0]
	wantStates := map[string]string{
		"REQ-REFUND": "paused", "REQ-REFUND-S1": "paused",
		"DSN-REFUND-CALC": "stale_completed", "TSK-REFUND-CALC": "stale_completed",
		"TST-REFUND-CALC": "stale_completed",
	}
	for _, node := range chain01.Nodes {
		if node.EffectiveState != wantStates[node.ID] {
			t.Errorf("node %s effective = %q, want %q", node.ID, node.EffectiveState, wantStates[node.ID])
		}
	}
}

func TestFixtureExemptionsAndOrphans(t *testing.T) {
	bundle := analyzeFixture(t)
	exemptions := bundle.Exemptions.Exemptions
	if len(exemptions) != 2 {
		t.Fatalf("exemptions len = %d", len(exemptions))
	}
	first := exemptions[0]
	if !first.Valid || !first.EvidenceHealthy["TST-AFTER-REFUND"] || !first.EvidenceHealthy["TST-REG-REFUND"] {
		t.Errorf("EXM-001 应有效且证据健康: %+v", first)
	}
	if first.RemainingCoverageBasis == "" {
		t.Error("EXM-001 必须写明剩余覆盖依据")
	}
	second := exemptions[1]
	if second.Valid {
		t.Error("EXM-002 应判定无效")
	}
	if len(second.ValidationIssues) != 2 {
		t.Fatalf("EXM-002 issues = %d, want 2", len(second.ValidationIssues))
	}
	if second.EvidenceHealthy["TST-SEARCH-INDEX-ALT"] {
		t.Error("EXM-002 未知证据应标记不健康")
	}

	wantOrphans := [][]string{{"DSN-SEARCH-RANK", "TSK-SEARCH-RANK", "TST-SEARCH-RANK"}}
	if !reflect.DeepEqual(bundle.Coverage.OrphanComponents, wantOrphans) {
		t.Errorf("orphanComponents = %v, want %v", bundle.Coverage.OrphanComponents, wantOrphans)
	}
}

func TestAnalysisDeterministic(t *testing.T) {
	project := loadFixtureProject(t)
	first, err := Analyze(project, DefaultGeneratedAt)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Analyze(project, DefaultGeneratedAt)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Metrics, second.Metrics) {
		t.Error("两次分析的指标不一致")
	}
	if !reflect.DeepEqual(first.Findings, second.Findings) {
		t.Error("两次分析的发现不一致")
	}
}
