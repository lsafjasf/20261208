package analytics

import "testing"

func TestProgressLargeCohortExposesDelta(t *testing.T) {
	analyzer, _, _ := newTestAnalyzer()
	progress := analyzer.Progress("g-big", "2026-Q1", "2026-Q2")

	if progress.Sparse {
		t.Fatal("g-big has enough individuals and must not be sparse")
	}
	if progress.AverageDelta == nil {
		t.Fatal("large cohort progress must include the exact average delta")
	}
	if *progress.AverageDelta <= 0 || progress.Direction != "improving" {
		t.Fatalf("mock Q2 scores are higher, got delta=%v direction=%s",
			*progress.AverageDelta, progress.Direction)
	}
	if len(progress.WeakTopics) == 0 {
		t.Fatal("progress must still surface aggregate weak points")
	}
}

func TestProgressSparseCohortBandOnly(t *testing.T) {
	analyzer, _, _ := newTestAnalyzer()
	progress := analyzer.Progress("g-small-a", "2026-Q1", "2026-Q2")

	if !progress.Sparse {
		t.Fatal("elective group is sparse")
	}
	if progress.AverageDelta != nil {
		t.Fatalf("sparse progress must withhold the exact delta, got %v", *progress.AverageDelta)
	}
	if progress.FromBand == "" || progress.ToBand == "" {
		t.Fatal("sparse progress must expose the two bands")
	}
	if progress.Direction == "" {
		t.Fatal("sparse progress must give a direction derived from bands")
	}
}
