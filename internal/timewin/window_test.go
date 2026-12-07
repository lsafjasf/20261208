package timewin

import (
	"testing"
	"time"
)

func TestWindowForEventUsesEventTime(t *testing.T) {
	// Event on 2026-12-06 late evening, ingested on 2026-12-08 morning.
	event := timeMust("2026-12-06T23:40:00+08:00")
	ingest := timeMust("2026-12-08T08:30:00+08:00")
	if got := WindowForEvent(event); got != "2026-12-06" {
		t.Fatalf("event window = %q, want 2026-12-06", got)
	}
	if !IsLate(event, ingest) {
		t.Fatal("record ingested after close+grace must be late")
	}
}

func TestSameDayIngestIsOnTime(t *testing.T) {
	event := timeMust("2026-12-06T20:40:00+08:00")
	ingest := timeMust("2026-12-06T20:45:00+08:00")
	if IsLate(event, ingest) {
		t.Fatal("same-day ingestion must not be late")
	}
	// The regular nightly bundle arrives on 12-08 02:00 but its facts were
	// ingested near event time; per-record ingest time keeps them on time.
	nightly := timeMust("2026-12-06T20:45:00+08:00")
	if IsLate(event, nightly) {
		t.Fatal("near-event ingest must stay on time")
	}
}

func TestCloseCutoff(t *testing.T) {
	cutoff := CloseCutoff("2026-12-06")
	want := timeMust("2026-12-08T00:00:00+08:00")
	if !cutoff.Equal(want) {
		t.Fatalf("cutoff = %s, want %s", cutoff, want)
	}
	if IsLate(timeMust("2026-12-06T23:05:00+08:00"), timeMust("2026-12-08T00:00:01+08:00")) == false {
		t.Fatal("one second past cutoff must be late")
	}
}

func TestFormatPercent(t *testing.T) {
	cases := map[float64]string{
		1.0 / 3.0:       "33.3",
		-0.4:            "-40.0",
		-3200.0 / 12000: "-26.7",
		0.0:             "0.0",
	}
	for dev, want := range cases {
		if got := FormatPercent(dev); got != want {
			t.Errorf("FormatPercent(%v) = %q, want %q", dev, got, want)
		}
	}
}

func timeMust(s string) time.Time {
	parsed, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return parsed
}
