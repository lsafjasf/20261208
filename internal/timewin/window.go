// Package timewin centralizes event-time window bucketing and the
// event-time vs ingest-time distinction.
package timewin

import (
	"fmt"
	"time"
)

// Location is the business timezone used for day windows. All fixture
// timestamps are +08:00.
var Location = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*60*60)
	}
	return loc
}()

// LateGrace is how long after a day window closes the pipeline still accepts
// records as on-time. A record whose ingest time passes the close+grace
// cutoff for its event window is a late-arriving record.
const LateGrace = 24 * time.Hour

// ParseWindow parses a "2006-01-02" window id into its local start instant.
func ParseWindow(windowID string) (time.Time, error) {
	start, err := time.ParseInLocation("2006-01-02", windowID, Location)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid window id %q: %w", windowID, err)
	}
	return start, nil
}

// Start returns the local midnight start of the window.
func Start(windowID string) time.Time {
	t, err := ParseWindow(windowID)
	if err != nil {
		panic(err)
	}
	return t
}

// End is the exclusive upper bound (next local midnight).
func End(windowID string) time.Time {
	return Start(windowID).Add(24 * time.Hour)
}

// CloseCutoff is the latest on-time ingest instant: window end plus grace.
func CloseCutoff(windowID string) time.Time {
	return End(windowID).Add(LateGrace)
}

// WindowForEvent assigns a record to its EVENT-time day window. Ingest time
// never moves a record between windows.
func WindowForEvent(eventTime time.Time) string {
	return eventTime.In(Location).Format("2006-01-02")
}

// IsLate reports whether a record was ingested after its event window's
// close+grace cutoff.
func IsLate(eventTime, ingestTime time.Time) bool {
	windowID := WindowForEvent(eventTime)
	return ingestTime.After(CloseCutoff(windowID))
}

// FormatPercent renders a deviation as a one-decimal percentage, matching
// the report wording (e.g. 0.3333 -> "33.3", -0.4 -> "-40.0").
func FormatPercent(deviation float64) string {
	return fmt.Sprintf("%.1f", deviation*100)
}
