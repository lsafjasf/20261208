package coverchain

import "testing"

func chainProjectWithTwoSubItems() *Project {
	items := []Item{
		{ID: "REQ-P", Stage: StageRequirement, Title: "父需求", Status: "active", Root: true},
		{ID: "REQ-P-S1", Stage: StageRequirement, Title: "子项 S1", Status: "active", ParentID: "REQ-P"},
		{ID: "REQ-P-S2", Stage: StageRequirement, Title: "子项 S2", Status: "active", ParentID: "REQ-P"},
		{ID: "DSN-S1", Stage: StageDesign, Title: "S1 设计", Status: "completed"},
		{ID: "TSK-S1-OK", Stage: StageTask, Title: "S1 完成任务", Status: "completed"},
		{ID: "TST-S1-OK", Stage: StageTest, Title: "S1 完成测试", Status: "passed"},
		{ID: "TSK-S1-OPEN", Stage: StageTask, Title: "S1 未完成任务", Status: "in_progress"},
		{ID: "TST-S1-OPEN", Stage: StageTest, Title: "S1 未完成测试", Status: "planned"},
		{ID: "DSN-S2", Stage: StageDesign, Title: "S2 设计", Status: "completed"},
		{ID: "TSK-S2-OK", Stage: StageTask, Title: "S2 完成任务", Status: "completed"},
		{ID: "TST-S2-OK", Stage: StageTest, Title: "S2 完成测试", Status: "passed"},
		{ID: "TSK-S2-OPEN", Stage: StageTask, Title: "S2 待办任务", Status: "todo"},
		{ID: "TST-S2-OPEN", Stage: StageTest, Title: "S2 计划测试", Status: "planned"},
	}
	links := []Link{
		{ID: "L-P1", From: "REQ-P", To: "REQ-P-S1", Relation: "decomposes"},
		{ID: "L-P2", From: "REQ-P", To: "REQ-P-S2", Relation: "decomposes"},
		{ID: "L-S11", From: "REQ-P-S1", To: "DSN-S1", Relation: "derives"},
		{ID: "L-S12", From: "DSN-S1", To: "TSK-S1-OK", Relation: "implements"},
		{ID: "L-S13", From: "TSK-S1-OK", To: "TST-S1-OK", Relation: "verifies"},
		{ID: "L-S14", From: "DSN-S1", To: "TSK-S1-OPEN", Relation: "implements"},
		{ID: "L-S15", From: "TSK-S1-OPEN", To: "TST-S1-OPEN", Relation: "verifies"},
		{ID: "L-S21", From: "REQ-P-S2", To: "DSN-S2", Relation: "derives"},
		{ID: "L-S22", From: "DSN-S2", To: "TSK-S2-OK", Relation: "implements"},
		{ID: "L-S23", From: "TSK-S2-OK", To: "TST-S2-OK", Relation: "verifies"},
		{ID: "L-S24", From: "DSN-S2", To: "TSK-S2-OPEN", Relation: "implements"},
		{ID: "L-S25", From: "TSK-S2-OPEN", To: "TST-S2-OPEN", Relation: "verifies"},
	}
	return &Project{
		Items: items, Links: links,
		Withdrawals: []Withdrawal{{
			ID: "WD-T", TargetID: "REQ-P", Reason: "父需求下线", Actor: "pm",
			CreatedAt: "2026-12-08T09:00:00+08:00", Source: "manual",
		}},
	}
}

func TestParentWithdrawalPausesEveryUnfinishedChain(t *testing.T) {
	bundle, err := Analyze(chainProjectWithTwoSubItems(), DefaultGeneratedAt)
	if err != nil {
		t.Fatal(err)
	}
	chains := bundle.WithdrawalChains.Chains
	if len(chains) != 4 {
		t.Fatalf("链路数 = %d, want 4", len(chains))
	}
	wantDispositions := []string{
		"stale_fully_completed", "paused_unfinished",
		"stale_fully_completed", "paused_unfinished",
	}
	for i, want := range wantDispositions {
		if chains[i].Disposition != want {
			t.Errorf("chain %d disposition = %q, want %q", i, chains[i].Disposition, want)
		}
	}
	if got := chains[1].UnfinishedIDs; len(got) != 2 || got[0] != "TSK-S1-OPEN" || got[1] != "TST-S1-OPEN" {
		t.Errorf("S1 未完成节点 = %v", got)
	}
	if got := chains[3].UnfinishedIDs; len(got) != 2 || got[0] != "TSK-S2-OPEN" || got[1] != "TST-S2-OPEN" {
		t.Errorf("S2 未完成节点 = %v", got)
	}
	for _, chain := range chains {
		for _, node := range chain.Nodes {
			if node.Stage == StageRequirement && node.EffectiveState != "paused" {
				t.Errorf("撤回下需求节点 %s 状态 = %q, want paused", node.ID, node.EffectiveState)
			}
		}
	}
	metrics := bundle.Metrics
	if metrics.PausedUnfinishedChainCount != 2 || metrics.StaleFullyCompletedChainCount != 2 {
		t.Errorf("链路计数 paused=%d stale=%d", metrics.PausedUnfinishedChainCount, metrics.StaleFullyCompletedChainCount)
	}
	if metrics.StaleCompletedUnderWithdrawal != 6 {
		t.Errorf("陈旧完成项 = %d, want 6", metrics.StaleCompletedUnderWithdrawal)
	}
	root := rootByID(bundle, "REQ-P")
	if root == nil || root.Disposition != "paused_unfinished" {
		t.Fatalf("父根撤回处置异常: %+v", root)
	}
	if len(root.PausedIDs) != 4 {
		t.Errorf("父根 pausedIds = %v, want 4 个未完成下游", root.PausedIDs)
	}
}

func TestBrokenLinkIsolatedToItsChain(t *testing.T) {
	project := &Project{
		Items: []Item{
			{ID: "REQ-Q", Stage: StageRequirement, Title: "搜索类需求", Status: "active", Root: true},
			{ID: "DSN-Q", Stage: StageDesign, Title: "设计", Status: "completed"},
			{ID: "TSK-OK", Stage: StageTask, Title: "健康任务", Status: "completed"},
			{ID: "TST-OK", Stage: StageTest, Title: "健康测试", Status: "passed"},
			{ID: "TSK-BAD", Stage: StageTask, Title: "断链任务", Status: "completed"},
		},
		Links: []Link{
			{ID: "L-Q1", From: "REQ-Q", To: "DSN-Q", Relation: "derives"},
			{ID: "L-Q2", From: "DSN-Q", To: "TSK-OK", Relation: "implements"},
			{ID: "L-Q3", From: "TSK-OK", To: "TST-OK", Relation: "verifies"},
			{ID: "L-Q4", From: "DSN-Q", To: "TSK-BAD", Relation: "implements"},
			{ID: "L-Q5", From: "TSK-BAD", To: "TST-MISSING", Relation: "verifies"},
		},
	}
	bundle, err := Analyze(project, DefaultGeneratedAt)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Metrics.FindingCount != 1 || bundle.Findings[0].Code != "broken_link" {
		t.Fatalf("应只有 1 条断链发现，实际 %+v", bundle.Findings)
	}
	if bundle.Findings[0].LinkIDs[0] != "L-Q5" {
		t.Errorf("断链 ID = %v", bundle.Findings[0].LinkIDs)
	}
	root := rootByID(bundle, "REQ-Q")
	if root.CoverageState != "partial" {
		t.Errorf("含断链但有健康分支时状态 = %q, want partial", root.CoverageState)
	}
	if len(root.Paths) != 2 {
		t.Fatalf("路径数 = %d, want 2", len(root.Paths))
	}
	if !root.Paths[0].Verified {
		t.Error("健康分支路径应验证通过")
	}
	if root.Paths[1].Verified || len(root.Paths[1].BrokenLinkIDs) != 1 || root.Paths[1].BrokenLinkIDs[0] != "L-Q5" {
		t.Errorf("断链分支路径应未验证并挂 L-Q5: %+v", root.Paths[1])
	}
	if bundle.Metrics.EffectiveTraceableCompletedItems != 4 {
		t.Errorf("有效可追溯完成 = %d, want 4（断链只影响 TSK-BAD 的测试边）", bundle.Metrics.EffectiveTraceableCompletedItems)
	}
}

func TestExemptionBasisAndEvidenceRules(t *testing.T) {
	project := &Project{
		Items: []Item{
			{ID: "REQ-E", Stage: StageRequirement, Title: "撤回需求", Status: "active", Root: true},
			{ID: "TST-E", Stage: StageTest, Title: "替代证据测试", Status: "passed"},
		},
		Withdrawals: []Withdrawal{{ID: "WD-E", TargetID: "REQ-E", Reason: "下线", Actor: "pm"}},
		Exemptions: []Exemption{
			{
				ID: "EX-OK", TargetID: "REQ-E", Kind: "withdrawal_residual", Approver: "boss",
				Reason: "有替代覆盖", RemainingCoverageBasis: "剩余覆盖依据：TST-E 完整覆盖剩余能力",
				EvidenceIDs: []string{"TST-E"}, CreatedAt: "2026-12-08T10:00:00+08:00",
			},
			{
				ID: "EX-BAD", TargetID: "TSK-GONE", Kind: "link_gap", Approver: "qa",
				Reason: "想保留完成状态", RemainingCoverageBasis: "",
				EvidenceIDs: []string{"TST-NOPE"}, CreatedAt: "2026-12-08T10:00:00+08:00",
			},
		},
	}
	bundle, err := Analyze(project, DefaultGeneratedAt)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Metrics.ExemptionValid != 1 || bundle.Metrics.ExemptionInvalid != 1 || bundle.Metrics.ExemptionCredited != 1 {
		t.Errorf("豁免计数 valid=%d invalid=%d credited=%d",
			bundle.Metrics.ExemptionValid, bundle.Metrics.ExemptionInvalid, bundle.Metrics.ExemptionCredited)
	}
	bad := bundle.Exemptions.Exemptions[1]
	if bad.Valid || len(bad.ValidationIssues) != 2 {
		t.Errorf("EX-BAD 应有两条校验问题: %+v", bad.ValidationIssues)
	}
	root := rootByID(bundle, "REQ-E")
	if root.CoverageState != "withdrawn_exempted" {
		t.Errorf("写明依据且证据健康的撤回豁免应抵补根覆盖，状态 = %q", root.CoverageState)
	}
}

func TestOrphanComponentExcludedFromCoverage(t *testing.T) {
	project := &Project{
		Items: []Item{
			{ID: "REQ-R", Stage: StageRequirement, Title: "正常需求", Status: "active", Root: true},
			{ID: "TST-R", Stage: StageTest, Title: "正常测试", Status: "passed"},
			{ID: "DSN-O", Stage: StageDesign, Title: "孤儿设计", Status: "completed"},
			{ID: "TSK-O", Stage: StageTask, Title: "孤儿任务", Status: "completed"},
			{ID: "TST-O", Stage: StageTest, Title: "孤儿测试", Status: "passed"},
		},
		Links: []Link{
			{ID: "L-R1", From: "REQ-R", To: "TST-R", Relation: "verifies"},
			{ID: "L-O1", From: "DSN-O", To: "TSK-O", Relation: "implements"},
			{ID: "L-O2", From: "TSK-O", To: "TST-O", Relation: "verifies"},
		},
	}
	bundle, err := Analyze(project, DefaultGeneratedAt)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Metrics.OrphanItemCount != 3 || bundle.Metrics.OrphanComponentCount != 1 {
		t.Errorf("孤儿计数 item=%d component=%d", bundle.Metrics.OrphanItemCount, bundle.Metrics.OrphanComponentCount)
	}
	if bundle.Metrics.RawCompletedDownstreamItems != 4 {
		t.Errorf("原始下游完成 = %d, want 4（含 3 个孤儿）", bundle.Metrics.RawCompletedDownstreamItems)
	}
	if bundle.Metrics.EffectiveTraceableCompletedItems != 1 {
		t.Errorf("有效可追溯完成 = %d, want 1（仅 TST-R）", bundle.Metrics.EffectiveTraceableCompletedItems)
	}
}
