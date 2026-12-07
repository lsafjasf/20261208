package recon

import "time"

// MockEvent is a single replayed fact from the local mock source.
type MockEvent struct {
	At     time.Time
	Amount float64
}

// MockSource replays a fixed set of events with a fixed clock so that
// cross-day and cross-timezone behaviour is reproducible locally.
type MockSource struct {
	Events []MockEvent
}

// SampleMock returns the standard replay fixture: one event just
// before midnight and one just after (Asia/Shanghai), plus a late
// duplicate of the first event that arrives after publication.
func SampleMock() MockSource {
	sh := mustLocation("Asia/Shanghai")
	return MockSource{Events: []MockEvent{
		{At: time.Date(2026, 3, 8, 23, 59, 30, 0, sh), Amount: 100},
		{At: time.Date(2026, 3, 9, 0, 0, 30, 0, sh), Amount: 50},
	}}
}

// DayBucket sums event amounts per local calendar day in loc.
func DayBucket(events []MockEvent, loc *time.Location) map[string]float64 {
	out := map[string]float64{}
	for _, e := range events {
		day := e.At.In(loc).Format("2006-01-02")
		out[day] += e.Amount
	}
	return out
}

// Replay builds one report per timezone for the given day from the
// mock events. The same physical events bucket differently across
// timezones, which is exactly the mismatch the diff view must
// attribute to the timezone source.
func (m MockSource) Replay(id, metric, caliber, day, snapshot string, generated time.Time, timezones ...string) []Report {
	ingested := generated
	reports := make([]Report, 0, len(timezones))
	for _, tz := range timezones {
		loc := mustLocation(tz)
		buckets := DayBucket(m.Events, loc)
		reports = append(reports, Report{
			ID:             id + "@" + tz,
			Metric:         metric,
			Caliber:        caliber,
			Timezone:       tz,
			SnapshotID:     snapshot,
			Generated:      generated,
			Value:          buckets[day],
			Version:        1,
			Kind:           KindPublished,
			FilterScope:    "day=" + day,
			LastIngestedAt: &ingested,
		})
	}
	return reports
}

func mustLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}
