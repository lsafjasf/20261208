package mockzone

import (
	"testing"
	"time"
)

func TestTZDataLoadsDeterministicBoundaries(t *testing.T) {
	data, err := TZData()
	if err != nil {
		t.Fatalf("TZData: %v", err)
	}
	if len(data) < 4 || string(data[:4]) != "TZif" {
		t.Fatalf("invalid TZif magic: %q", data[:4])
	}

	loc, err := Location()
	if err != nil {
		t.Fatalf("LoadLocationFromTZData: %v", err)
	}
	transitions := Transitions()
	spring := transitions[0].UTCInstant
	fall := transitions[1].UTCInstant

	checks := []struct {
		name      string
		at        time.Time
		wantLocal string
		wantZone  string
		wantOff   int
	}{
		{"spring before", spring.Add(-time.Second), "2026-03-08T01:59:59", StandardAbbr, StandardOffset},
		{"spring transition", spring, "2026-03-08T03:00:00", DaylightAbbr, DaylightOffset},
		{"fall first occurrence start", fall.Add(-time.Hour), "2026-11-01T01:00:00", DaylightAbbr, DaylightOffset},
		{"fall transition/second start", fall, "2026-11-01T01:00:00", StandardAbbr, StandardOffset},
		{"fall after", fall.Add(time.Second), "2026-11-01T01:00:01", StandardAbbr, StandardOffset},
	}

	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			got := check.at.In(loc)
			zone, offset := got.Zone()
			if got.Format(LocalWallLayoutTest) != check.wantLocal {
				t.Fatalf("local = %s, want %s", got.Format(LocalWallLayoutTest), check.wantLocal)
			}
			if zone != check.wantZone || offset != check.wantOff {
				t.Fatalf("zone = %s/%d, want %s/%d", zone, offset, check.wantZone, check.wantOff)
			}
		})
	}
}

const LocalWallLayoutTest = "2006-01-02T15:04:05"
