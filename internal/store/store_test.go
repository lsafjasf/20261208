package store_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"loadforecast/internal/domain"
	"loadforecast/internal/store"
)

func TestWritesSeparateJSONFiles(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "data")
	st := store.New(dir)
	if err := st.Load(ctx); err != nil {
		t.Fatal(err)
	}

	version := domain.ForecastVersion{
		CurveID:     "c",
		Source:      domain.SourceBaseline,
		Interval:    domain.Interval{Lower: 1, Upper: 2},
		Locked:      false,
		LineageNote: "base",
		CreatedAt:   time.Now(),
	}
	lineage := domain.LineageEntry{
		CurveID: "c",
		Source:  domain.SourceBaseline,
		Note:    "base",
		At:      time.Now(),
	}
	if err := st.Commit(ctx, version, lineage); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := st.AppendApproval(ctx, domain.ApprovalRecord{
		ID: "apr-1", CurveID: "c",
		BeforeInterval: domain.Interval{Lower: 1, Upper: 2},
		AfterInterval:  domain.Interval{Lower: 0, Upper: 3},
		CreatedAt:      time.Now(),
	}); err != nil {
		t.Fatalf("approval: %v", err)
	}

	for _, name := range []string{
		"versions.json", "lineage.json", "approvals.json",
		"observations.json", "state.json",
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("expected file %s: %v", name, err)
		}
	}

	got, err := st.Version(ctx, 1)
	if err != nil {
		t.Fatalf("read version: %v", err)
	}
	if got.CurveID != "c" {
		t.Fatalf("unexpected version: %+v", got)
	}
	entries := st.LineageOf(ctx, "c")
	if len(entries) != 1 || entries[0].ChildVersion != 1 {
		t.Fatalf("lineage child version not backfilled: %+v", entries)
	}
}
