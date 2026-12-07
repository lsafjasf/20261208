package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func testPlan(t *testing.T) (Scenario, Plan) {
	t.Helper()
	sc := BuiltinScenario()
	return sc, BuildPlan(&sc)
}

func mappingByID(t *testing.T, p Plan, id string) *Mapping {
	t.Helper()
	for _, m := range p.Mappings {
		if m.MappingID == id {
			return m
		}
	}
	t.Fatalf("mapping %s not found", id)
	return nil
}

func TestGoldenMockRecordsSerialization(t *testing.T) {
	sc := BuiltinScenario()
	data, err := MarshalJSONDocument(sc.Records)
	if err != nil {
		t.Fatal(err)
	}
	got := sha256.Sum256(data)
	const want = "38eb72bbd07dd863ab97de869bce42fd8079a771ec9e1b077abbfe9359437ed6"
	if hex.EncodeToString(got[:]) != want {
		t.Fatalf("mock records hash = %s, want %s", hex.EncodeToString(got[:]), want)
	}
	if len(data) != 3049 {
		t.Fatalf("mock records bytes = %d, want 3049", len(data))
	}
	if sc.Records.Seed != 40007 || len(sc.Records.Rows) != 8 {
		t.Fatalf("unexpected fixture seed/rows: %d/%d", sc.Records.Seed, len(sc.Records.Rows))
	}
}

func TestPlanBucketsAndSummary(t *testing.T) {
	_, p := testPlan(t)
	s := p.Summary
	if s.TotalStructuralMappings != 10 || s.ChangedFields != 10 {
		t.Errorf("counts total/changed = %d/%d, want 10/10", s.TotalStructuralMappings, s.ChangedFields)
	}
	if len(p.AutoMigratable) != 5 || s.AutoMigratable != 5 {
		t.Errorf("auto = %d (summary %d), want 5", len(p.AutoMigratable), s.AutoMigratable)
	}
	if len(p.Blockers) != 3 || s.Blockers != 3 {
		t.Errorf("blockers = %d, want 3", len(p.Blockers))
	}
	if len(p.Watchlist) != 1 || s.Watchlist != 1 {
		t.Errorf("watchlist = %d, want 1", len(p.Watchlist))
	}
	if len(p.NoImpact) != 1 || s.NoImpact != 1 {
		t.Errorf("noImpact = %d, want 1", len(p.NoImpact))
	}
	if s.RunningTasks != 4 || s.ActiveTasks != 5 || s.RunningAffectedTasks != 4 {
		t.Errorf("task counts running/active/runningAffected = %d/%d/%d, want 4/5/4",
			s.RunningTasks, s.ActiveTasks, s.RunningAffectedTasks)
	}
	if !s.OpenStructuralRisk || s.FullMigrationAllowed || !s.AutomaticSubsetAllowed {
		t.Errorf("gates wrong: risk=%v full=%v autoSubset=%v",
			s.OpenStructuralRisk, s.FullMigrationAllowed, s.AutomaticSubsetAllowed)
	}
	wantMsg := "仍有运行中任务绑定旧版 orders-v1；4 个变更字段存在阻断或观察项，结构风险未解除"
	if s.RiskMessage != wantMsg {
		t.Errorf("riskMessage = %q, want %q", s.RiskMessage, wantMsg)
	}

	vc := p.VersionComparison
	if vc.SchemaID != "commerce.orders" || vc.OldVersion != "orders-v1" || vc.NewVersion != "orders-v2" {
		t.Fatalf("version comparison header wrong: %+v", vc)
	}
	if len(vc.Tasks) != 6 {
		t.Fatalf("tasks = %d, want 6", len(vc.Tasks))
	}
	staleRunning := 0
	for _, task := range vc.Tasks {
		if !task.ReferencesChangedField {
			t.Errorf("task %s should reference a changed field", task.TaskID)
		}
		if task.Running && task.VersionState == "stale" {
			staleRunning++
		}
	}
	if staleRunning != 3 {
		t.Errorf("stale running tasks = %d, want 3", staleRunning)
	}
}

func TestOrderStatusEnumContainmentBlocker(t *testing.T) {
	_, p := testPlan(t)
	m := mappingByID(t, p, "map-order_status")
	if m.Decision != DecisionBlocked || m.Bucket != BucketBlockers || m.AutoMigratable {
		t.Fatalf("status mapping classification wrong: %s/%s auto=%v", m.Decision, m.Bucket, m.AutoMigratable)
	}
	c := m.Containment
	if c == nil || c.Verdict != VerdictIncompatible {
		t.Fatalf("containment = %+v, want incompatible", c)
	}
	if c.CheckedValues != 8 || c.FittedValues != 7 || len(c.Mismatches) != 1 {
		t.Fatalf("containment counts = %d/%d mismatches=%d", c.CheckedValues, c.FittedValues, len(c.Mismatches))
	}
	mm := c.Mismatches[0]
	if mm.Row != 7 || mm.JSONType != "string" || mm.Value != "refunded" {
		t.Fatalf("mismatch = %+v", mm)
	}
	if mm.Reason != `"refunded" is not one of enum<created,paid,shipped,canceled>` {
		t.Fatalf("mismatch reason = %q", mm.Reason)
	}
	if len(m.AffectedTasks) != 1 || m.AffectedTasks[0].TaskID != "task-invoice-queue" {
		t.Fatalf("affected tasks = %+v", m.AffectedTasks)
	}
	if m.RequiresRunningTaskRestart {
		t.Error("queued-only dependency must not require running-task restart")
	}
	if len(m.Blockers) != 2 || m.Blockers[0] != c.Reason {
		t.Fatalf("blocker lines = %+v", m.Blockers)
	}
}

func TestMixedSignalAnyToStringBlocker(t *testing.T) {
	_, p := testPlan(t)
	m := mappingByID(t, p, "map-mixed_signal")
	if m.Decision != DecisionBlocked {
		t.Fatalf("mixed_signal decision = %s", m.Decision)
	}
	c := m.Containment
	if c.FittedValues != 2 || len(c.Mismatches) != 6 {
		t.Fatalf("mixed containment fitted=%d mismatches=%d", c.FittedValues, len(c.Mismatches))
	}
	rows := []int{1, 3, 4, 5, 6, 7}
	for i, wantRow := range rows {
		if c.Mismatches[i].Row != wantRow {
			t.Errorf("mismatch[%d] row = %d, want %d", i, c.Mismatches[i].Row, wantRow)
		}
	}
	if c.Mismatches[3].Reason != "expected JSON string" || c.Mismatches[3].Value != 3.25 {
		t.Errorf("float mismatch wrong: %+v", c.Mismatches[3])
	}
	if c.Mismatches[2].JSONType != "null" || c.Mismatches[2].Reason != "null value is not allowed by non-null target" {
		t.Errorf("null mismatch wrong: %+v", c.Mismatches[2])
	}
	if !m.RequiresRunningTaskRestart || len(m.AffectedTasks) != 1 || m.AffectedTasks[0].TaskID != "task-risk-signal" {
		t.Errorf("mixed affected/restart wrong: %+v restart=%v", m.AffectedTasks, m.RequiresRunningTaskRestart)
	}
	if len(m.Reasons) != 2 || m.Reasons[1] != restartReason {
		t.Errorf("mixed reasons = %+v", m.Reasons)
	}
}

func TestEventPayloadWatchUndetermined(t *testing.T) {
	_, p := testPlan(t)
	m := mappingByID(t, p, "map-event_payload")
	if m.Decision != DecisionWatch || m.Bucket != BucketWatch || m.AutoMigratable {
		t.Fatalf("event_payload classification wrong: %s/%s", m.Decision, m.Bucket)
	}
	c := m.Containment
	if c.Verdict != VerdictUndetermined || c.FittedValues != 8 {
		t.Fatalf("event containment = %+v", c)
	}
	wantWatch := "all 8 samples fit, but any does not guarantee every old value fits object; manual observation required"
	if c.Reason != wantWatch || len(m.WatchReasons) != 1 || m.WatchReasons[0] != wantWatch {
		t.Errorf("watch reasons wrong: cont=%q watch=%v", c.Reason, m.WatchReasons)
	}
	wantPolicy := "容纳性无法证明；进入观察名单，不使用默认值或抽样通过"
	if m.Reasons[0] != wantPolicy {
		t.Errorf("watch policy reason = %q", m.Reasons[0])
	}
}

func TestAutoMappingsContainmentAndOrder(t *testing.T) {
	_, p := testPlan(t)
	cases := []struct {
		id      string
		verdict string
		fitted  int
		reason  string
	}{
		{"map-order_identity", VerdictCompatible, 8, "type relation is safe and all observed values fit"},
		{"map-order_amount", VerdictCompatible, 8, "type relation is safe and all observed values fit"},
		{"map-trace_identifier", VerdictCompatible, 8, "all 8 observed values satisfy uuid"},
		{"map-customer_note", VerdictCompatible, 8, "type relation is safe and all observed values fit"},
	}
	for _, tc := range cases {
		m := mappingByID(t, p, tc.id)
		if m.Decision != DecisionAuto || !m.AutoMigratable {
			t.Errorf("%s decision = %s", tc.id, m.Decision)
		}
		if m.Containment == nil || m.Containment.Verdict != tc.verdict || m.Containment.FittedValues != tc.fitted || m.Containment.Reason != tc.reason {
			t.Errorf("%s containment = %+v", tc.id, m.Containment)
		}
	}
	identity := mappingByID(t, p, "map-order_identity")
	if len(identity.AffectedTasks) != 2 {
		t.Fatalf("identity affected = %d", len(identity.AffectedTasks))
	}
	if identity.AffectedTasks[0].TaskID != "task-current-dashboard" || identity.AffectedTasks[1].TaskID != "task-order-stream" {
		t.Errorf("identity affected order = [%s,%s]", identity.AffectedTasks[0].TaskID, identity.AffectedTasks[1].TaskID)
	}
	if identity.AffectedTasks[0].Action != "运行中任务已位于新版本；迁移后校验其读取结果" {
		t.Errorf("dashboard action = %q", identity.AffectedTasks[0].Action)
	}
	if identity.AffectedTasks[1].Action != actionStaleRunning {
		t.Errorf("stream action = %q", identity.AffectedTasks[1].Action)
	}
}

func TestDeleteClassifications(t *testing.T) {
	_, p := testPlan(t)
	archived := mappingByID(t, p, "map-archived_at")
	if archived.Decision != DecisionBlocked || len(archived.Blockers) != 1 {
		t.Fatalf("archived_at = %s blockers=%v", archived.Decision, archived.Blockers)
	}
	wantBlocker := "字段已删除，但 1 个旧版活跃任务仍依赖它（task-order-archive）"
	if archived.Blockers[0] != wantBlocker {
		t.Errorf("archived blocker = %q", archived.Blockers[0])
	}
	if archived.Containment != nil || archived.NewField != nil {
		t.Error("deleted mapping must not carry a target containment")
	}
	legacy := mappingByID(t, p, "map-legacy_flag")
	if legacy.Decision != DecisionNoImpact || len(legacy.AffectedTasks) != 1 || legacy.AffectedTasks[0].RiskOpen {
		t.Fatalf("legacy_flag classification wrong: %+v", legacy)
	}
	wantReason := "删除仅被终态任务引用（task-legacy-report）；不阻断当前运行，但保留历史映射和回滚依据"
	if legacy.Reasons[0] != wantReason {
		t.Errorf("legacy reason = %q", legacy.Reasons[0])
	}
}

func TestAddedOptionalMappingHasNoDefault(t *testing.T) {
	_, p := testPlan(t)
	channel := mappingByID(t, p, "map-sales_channel")
	if channel.Decision != DecisionAuto || channel.OldField != nil || channel.Containment != nil {
		t.Fatalf("sales_channel mapping wrong: %+v", channel)
	}
	if channel.Transform != "leave-absent-until-upstream-writes" || len(channel.AffectedTasks) != 0 {
		t.Errorf("sales_channel transform/affected wrong: %q %+v", channel.Transform, channel.AffectedTasks)
	}
}

func TestPlanJSONRoundTrip(t *testing.T) {
	_, p := testPlan(t)
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var back Plan
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if len(back.Mappings) != 10 || back.Summary.RiskMessage != p.Summary.RiskMessage {
		t.Fatal("plan JSON round-trip lost data")
	}
}
