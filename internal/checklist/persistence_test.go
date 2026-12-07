package checklist

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"metricmigration/internal/lineage"
	"metricmigration/internal/migration"
)

func TestWriteJSONCoexistsWithLegacyExplanation(t *testing.T) {
	dir := t.TempDir()

	// 模拟已有的旧解释文件，清单写入后必须原样保留。
	legacyPath := filepath.Join(dir, "legacy_explanation.txt")
	legacyContent := []byte("旧解释：不得被迁移清单覆盖。\n")
	if err := os.WriteFile(legacyPath, legacyContent, 0o644); err != nil {
		t.Fatal(err)
	}

	list := migration.Checklist{
		Batches: []migration.BatchResult{
			{
				BatchID: "batch-1",
				Items: []migration.CheckItem{
					{
						OldMetricID:       "old",
						LegacyExplanation: "条目内保留的旧解释",
						Status:            migration.StatusBlocked,
						DependentMetrics:  []string{},
						RemainingCallers:  []lineage.ReferencingCaller{},
					},
				},
			},
		},
	}

	path, err := WriteJSON(dir, DefaultFileName, list)
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var decoded migration.Checklist
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("清单不是合法 JSON: %v", err)
	}
	if got := decoded.Batches[0].Items[0].LegacyExplanation; got != "条目内保留的旧解释" {
		t.Fatalf("旧解释未随清单保留: %q", got)
	}

	kept, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatalf("旧解释文件应继续存在: %v", err)
	}
	if string(kept) != string(legacyContent) {
		t.Fatalf("旧解释文件被改动: %q", kept)
	}
}
