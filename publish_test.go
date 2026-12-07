package recon

import (
	"testing"
	"time"
)

func TestLateDataBecomesSupplemental(t *testing.T) {
	s := &Store{}
	first := baseReport()
	if _, err := Ingest(s, first); err != nil {
		t.Fatal(err)
	}

	late := baseReport()
	late.Kind = KindSupplemental
	late.Value = 120
	ingested := first.Generated.Add(2 * time.Hour)
	late.LastIngestedAt = &ingested
	res, err := Ingest(s, late)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stored.Kind != KindSupplemental || res.Stored.Version != 2 {
		t.Fatalf("late data must be supplemental v2, got %+v", res.Stored)
	}

	kept, ok := s.Find("r1", 1)
	if !ok || kept.Value != 100 || kept.Kind != KindPublished {
		t.Fatalf("published version must stay untouched, got %+v ok=%v", kept, ok)
	}
}

func TestPublishedOverwriteRejected(t *testing.T) {
	s := &Store{}
	if _, err := Ingest(s, baseReport()); err != nil {
		t.Fatal(err)
	}
	again := baseReport()
	again.Value = 999
	if _, err := Ingest(s, again); err == nil {
		t.Fatal("republishing over a published report must be rejected")
	}
	if got := len(s.Reports); got != 1 {
		t.Fatalf("store mutated on rejected ingest, reports=%d", got)
	}
}

func TestStoreRoundTripKeepsBasisAndConclusionTogether(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Ingest(s, baseReport()); err != nil {
		t.Fatal(err)
	}
	view, err := Diff(baseReport(), baseReport())
	if err != nil {
		t.Fatal(err)
	}
	s.Record(Reconciliation{
		ID:         "rec-1",
		Metric:     "sales",
		CreatedAt:  time.Now().UTC(),
		Basis:      view,
		Conclusion: "no action; reports agree",
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	back, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Reconciliations) != 1 {
		t.Fatalf("reconciliations lost: %d", len(back.Reconciliations))
	}
	rec := back.Reconciliations[0]
	if rec.Basis.Metric != "sales" || rec.Conclusion == "" {
		t.Fatalf("basis and conclusion must be stored side by side: %+v", rec)
	}
	if len(back.Reports) != 1 {
		t.Fatalf("reports lost: %d", len(back.Reports))
	}
}
