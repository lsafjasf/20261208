// Package replay implements a local deterministic mock that re-enacts an
// anomalous batch. No network or external service is involved.
package replay

import (
	"fmt"
	"hash/fnv"
	"math/rand"
	"time"

	"faultrca/internal/domain"
)

// Replayer produces synthetic records that re-enact one anomalous batch.
type Replayer interface {
	Replay(batchID string, seedRecords []domain.LogRecord, now time.Time) []domain.LogRecord
}

// MockReplayer is deterministic: the same batch always yields the same run,
// so a replay can be reproduced by another analyst.
type MockReplayer struct {
	// EventsPerWindow controls how many synthetic records each replay window
	// contains. Zero falls back to a sensible default.
	EventsPerWindow int
	Windows         int
}

func NewMock() *MockReplayer {
	return &MockReplayer{EventsPerWindow: 3, Windows: 2}
}

func seededRand(seed string) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(seed))
	return rand.New(rand.NewSource(int64(h.Sum64())))
}

// Replay regenerates the observed fault pattern for batchID locally. Each
// synthetic record is tagged Source="mock_replay" and given a stable ID so
// repeated replays do not duplicate evidence.
func (m *MockReplayer) Replay(batchID string, seedRecords []domain.LogRecord, now time.Time) []domain.LogRecord {
	if m.EventsPerWindow <= 0 {
		m.EventsPerWindow = 3
	}
	if m.Windows <= 0 {
		m.Windows = 2
	}
	now = now.UTC()

	devices, shifts, codes := distinctDimensions(seedRecords, batchID)
	if len(devices) == 0 {
		devices = []string{"DEV-UNKNOWN"}
	}
	if len(shifts) == 0 {
		shifts = []string{"SHIFT-UNKNOWN"}
	}
	if len(codes) == 0 {
		codes = []string{"F-UNKNOWN"}
	}

	rng := seededRand("replay:" + batchID)
	severities := []domain.Severity{
		domain.SeverityWarning,
		domain.SeverityWarning,
		domain.SeverityCritical,
	}

	var out []domain.LogRecord
	windowSize := time.Hour
	base := now.Add(-time.Duration(m.Windows) * windowSize)
	for w := 0; w < m.Windows; w++ {
		winStart := base.Add(time.Duration(w) * windowSize)
		for i := 0; i < m.EventsPerWindow; i++ {
			device := devices[rng.Intn(len(devices))]
			shift := shifts[rng.Intn(len(shifts))]
			code := codes[rng.Intn(len(codes))]
			sev := severities[rng.Intn(len(severities))]
			occurred := winStart.Add(time.Duration(rng.Intn(int(windowSize.Seconds()))) * time.Second)
			id := fmt.Sprintf("replay-%s-%d-%d-%s-%s", batchID, w, i, device, code)
			out = append(out, domain.LogRecord{
				ID:         id,
				OccurredAt: occurred,
				IngestedAt: now,
				DeviceID:   device,
				BatchID:    batchID,
				Shift:      shift,
				FaultCode:  code,
				Severity:   sev,
				Source:     "mock_replay",
			})
		}
	}
	return out
}

func distinctDimensions(records []domain.LogRecord, batchID string) (devices, shifts, codes []string) {
	devSeen := map[string]bool{}
	shiftSeen := map[string]bool{}
	codeSeen := map[string]bool{}
	for _, rec := range records {
		if rec.BatchID != batchID {
			continue
		}
		if !devSeen[rec.DeviceID] {
			devSeen[rec.DeviceID] = true
			devices = append(devices, rec.DeviceID)
		}
		if !shiftSeen[rec.Shift] {
			shiftSeen[rec.Shift] = true
			shifts = append(shifts, rec.Shift)
		}
		if !codeSeen[rec.FaultCode] {
			codeSeen[rec.FaultCode] = true
			codes = append(codes, rec.FaultCode)
		}
	}
	return devices, shifts, codes
}

// IsAnomalousBatch flags batches whose fault volume both clears an absolute
// minimum and clearly exceeds the cohort average. The absolute floor stops
// a single tiny batch from looking anomalous in an otherwise quiet plant.
func IsAnomalousBatch(counts map[string]int, minCount int) map[string]bool {
	if len(counts) == 0 {
		return map[string]bool{}
	}
	var sum int
	for _, n := range counts {
		sum += n
	}
	mean := float64(sum) / float64(len(counts))

	out := map[string]bool{}
	for batch, n := range counts {
		if n >= minCount && float64(n) >= 1.8*mean {
			out[batch] = true
		}
	}
	return out
}
