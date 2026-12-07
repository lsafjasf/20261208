package lineage

import "testing"

func TestScanReferencesKeepsOnlyCallersStillPointingAtOldMetric(t *testing.T) {
	g := Build(Registry{
		Metrics: []Metric{{ID: "old"}, {ID: "alias"}, {ID: "new"}},
		Edges: []Edge{
			{From: "alias", To: "old", Kind: EdgeAlias},
		},
		Callers: []Caller{
			{ID: "direct", Kind: CallerReport, Name: "直接引用", MetricID: "old", Migrated: false},
			{ID: "via-alias", Kind: CallerChart, Name: "经由别名", MetricID: "alias", Migrated: false},
			{ID: "already-migrated", Kind: CallerCronjob, Name: "已迁移", MetricID: "new", Migrated: true},
			{ID: "switched-but-old-id", Kind: CallerReport, Name: "已换口径", MetricID: "old", Migrated: true},
		},
	})

	found := g.ScanReferences("old")
	if len(found) != 2 {
		t.Fatalf("got %d referencing callers, want 2: %+v", len(found), found)
	}

	ids := map[string]bool{}
	for _, ref := range found {
		ids[ref.Caller.ID] = true
		if len(ref.ViaPath) == 0 {
			t.Errorf("caller %s missing via path", ref.Caller.ID)
		}
	}
	if !ids["direct"] || !ids["via-alias"] {
		t.Fatalf("unexpected caller set: %v", ids)
	}

	aliasRef := found[1]
	if aliasRef.Caller.ID != "via-alias" {
		aliasRef = found[0]
	}
	if got := aliasRef.ViaPathEdge; len(got) != 1 || got[0] != EdgeAlias {
		t.Fatalf("via-alias edge kinds = %v, want [alias]", got)
	}
}

func TestScanReferencesEmptyWhenAllMigrated(t *testing.T) {
	g := Build(Registry{
		Metrics: []Metric{{ID: "old"}, {ID: "alias"}},
		Edges:   []Edge{{From: "alias", To: "old", Kind: EdgeAlias}},
		Callers: []Caller{
			{ID: "gone", Kind: CallerReport, MetricID: "alias", Migrated: true},
		},
	})
	if found := g.ScanReferences("old"); len(found) != 0 {
		t.Fatalf("expected no referencing callers, got %+v", found)
	}
}
