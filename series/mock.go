package series

import "time"

// MockMetricID is the identifier used by the local mock feed.
const MockMetricID = "metric.requests_per_minute"

// MockSamples returns a deterministic local mock feed containing two blocks
// of missing values. The gaps are contiguous so block-level missingness can
// be detected and filled without any network dependency.
func MockSamples() []Sample {
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	hour := func(h int) time.Time { return base.Add(time.Duration(h) * time.Hour) }
	values := []float64{
		10, // 00:00
		12, // 01:00
		14, // 02:00
		0,  // 03:00 missing (block B1 starts)
		0,  // 04:00 missing (block B1 ends)
		20, // 05:00
		22, // 06:00
		0,  // 07:00 missing (block B2 starts)
		0,  // 08:00 missing (block B2 ends)
		28, // 09:00
		30, // 10:00
		32, // 11:00
	}
	missing := map[int]bool{3: true, 4: true, 7: true, 8: true}
	samples := make([]Sample, len(values))
	for i, value := range values {
		samples[i] = Sample{Timestamp: hour(i)}
		if !missing[i] {
			value := value
			samples[i].Value = &value
		}
	}
	return samples
}
