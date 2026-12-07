package recon

import (
	"testing"
	"time"
)

func TestMockReplayCrossTimezone(t *testing.T) {
	generated := time.Date(2026, 3, 9, 1, 0, 0, 0, time.UTC)
	reports := SampleMock().Replay("daily-sales", "sales", "gross", "2026-03-08",
		"snap-1", generated, "Asia/Shanghai", "UTC")
	if len(reports) != 2 {
		t.Fatalf("reports=%d", len(reports))
	}
	sh, utc := reports[0], reports[1]
	// The 00:00:30 Shanghai event on 2026-03-09 is still 2026-03-08 in
	// UTC, so the same mock events produce different 2026-03-08 buckets.
	if sh.Value != 100 {
		t.Fatalf("Shanghai bucket=%v, want 100", sh.Value)
	}
	if utc.Value != 150 {
		t.Fatalf("UTC bucket=%v, want 150", utc.Value)
	}

	v, err := Diff(sh, utc)
	if err != nil {
		t.Fatal(err)
	}
	if v.Fallback {
		t.Fatalf("replay reports must be diffable, got %+v", v)
	}
	found := false
	for _, s := range v.Sources {
		if s == SourceTimezone {
			found = true
		}
	}
	if !found {
		t.Fatalf("timezone must be named as a diff source: %v", v.Sources)
	}
	if v.Delta != 50 {
		t.Fatalf("delta=%v, want 50", v.Delta)
	}
}

func TestMockReplayCrossDay(t *testing.T) {
	events := SampleMock().Events
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	buckets := DayBucket(events, loc)
	if buckets["2026-03-08"] != 100 || buckets["2026-03-09"] != 50 {
		t.Fatalf("cross-day buckets wrong: %v", buckets)
	}
}
