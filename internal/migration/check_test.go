package migration_test

import (
	"testing"

	"metricmigration/internal/batchplan"
	"metricmigration/internal/lineage"
	"metricmigration/internal/migration"
	"metricmigration/internal/mockdata"
)

func runMockChecklist() migration.Checklist {
	graph := lineage.Build(mockdata.Registry())
	return migration.Run(graph, batchplan.Batches())
}

func TestBlockedWhenStillReferencedDespiteOwnerOffline(t *testing.T) {
	list := runMockChecklist()
	gmv := list.Batches[0].Items[0]

	if gmv.Status != migration.StatusBlocked {
		t.Fatalf("gmv status = %s, want blocked", gmv.Status)
	}
	if gmv.OwnerConfirmed != true || gmv.MigrationComplete != false {
		t.Fatalf("负责人确认不应等同于迁移完成: %+v", gmv)
	}
	if gmv.DeactivateRequested != true {
		t.Fatalf("mock 场景应包含负责人下线请求")
	}
	if len(gmv.RemainingCallers) != 3 {
		t.Fatalf("剩余调用方 = %d, want 3", len(gmv.RemainingCallers))
	}

	kinds := map[lineage.CallerKind]bool{}
	for _, ref := range gmv.RemainingCallers {
		kinds[ref.Caller.Kind] = true
	}
	for _, want := range []lineage.CallerKind{lineage.CallerReport, lineage.CallerChart, lineage.CallerCronjob} {
		if !kinds[want] {
			t.Fatalf("残留调用方缺少类型 %s: %v", want, kinds)
		}
	}
}

func TestAliasAndDerivedDependentsDiscovered(t *testing.T) {
	gmv := runMockChecklist().Batches[0].Items[0]
	want := []string{"metric_gmv_alias", "metric_gmv_daily", "metric_gmv_rollup"}
	if len(gmv.DependentMetrics) != len(want) {
		t.Fatalf("dependents = %v, want %v", gmv.DependentMetrics, want)
	}
	for i, id := range want {
		if gmv.DependentMetrics[i] != id {
			t.Fatalf("dependents = %v, want %v", gmv.DependentMetrics, want)
		}
	}

	for _, ref := range gmv.RemainingCallers {
		if ref.Caller.ID == "cht_gmv_trend" {
			wantPath := []string{"metric_gmv_rollup", "metric_gmv_daily", "metric_gmv_old"}
			if len(ref.ViaPath) != len(wantPath) {
				t.Fatalf("rollup via path = %v, want %v", ref.ViaPath, wantPath)
			}
			for i := range wantPath {
				if ref.ViaPath[i] != wantPath[i] {
					t.Fatalf("rollup via path = %v, want %v", ref.ViaPath, wantPath)
				}
			}
		}
	}
}

func TestAllowedWhenReferenceScanIsEmpty(t *testing.T) {
	dau := runMockChecklist().Batches[1].Items[0]
	if dau.Status != migration.StatusAllowed {
		t.Fatalf("dau status = %s, want allowed", dau.Status)
	}
	if !dau.MigrationComplete || len(dau.RemainingCallers) != 0 {
		t.Fatalf("dau 应判定为迁移完成且无残留调用方: %+v", dau)
	}
	if dau.ReplacementMetricID != "metric_dau_new" || dau.Confirmer != "李强" {
		t.Fatalf("替代口径或确认人记录错误: %+v", dau)
	}
}
