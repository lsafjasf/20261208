// Package aggregate turns raw manufacturing logs into root-cause
// candidates by grouping them into fixed time windows and metadata keys.
package aggregate

import (
	"sort"
	"time"

	"faultrca/internal/domain"
)

// Config controls windowing and the low-sample threshold.
type Config struct {
	WindowSize time.Duration
	Now        time.Time
}

// Aggregator builds candidates from log records.
type Aggregator struct {
	cfg Config
}

func New(cfg Config) *Aggregator {
	if cfg.WindowSize <= 0 {
		cfg.WindowSize = time.Hour
	}
	if cfg.Now.IsZero() {
		cfg.Now = time.Now().UTC()
	}
	return &Aggregator{cfg: cfg}
}

func (a *Aggregator) windowStart(t time.Time) time.Time {
	return t.UTC().Truncate(a.cfg.WindowSize)
}

// Aggregate groups records into candidates. backfilledIDs marks records that
// arrived late or came from a mock replay; their candidates inherit the flag.
func (a *Aggregator) Aggregate(records []domain.LogRecord, backfilledIDs map[string]bool) []domain.Candidate {
	type acc struct {
		key       domain.CandidateKey
		windows   map[time.Time]*domain.WindowStat
		count     int
		critical  int
		severity  float64
		firstSeen time.Time
		lastSeen  time.Time
		backfill  bool
	}

	groups := map[domain.CandidateKey]*acc{}
	var order []domain.CandidateKey

	for _, rec := range records {
		key := domain.CandidateKey{
			DeviceID:  rec.DeviceID,
			BatchID:   rec.BatchID,
			Shift:     rec.Shift,
			FaultCode: rec.FaultCode,
		}
		g, ok := groups[key]
		if !ok {
			g = &acc{key: key, windows: map[time.Time]*domain.WindowStat{}}
			groups[key] = g
			order = append(order, key)
		}

		ws := a.windowStart(rec.OccurredAt)
		w, ok := g.windows[ws]
		if !ok {
			w = &domain.WindowStat{
				WindowStart: ws,
				WindowEnd:   ws.Add(a.cfg.WindowSize),
				RecordIDs:   nil,
			}
			g.windows[ws] = w
		}
		w.Count++
		w.RecordIDs = append(w.RecordIDs, rec.ID)
		if rec.Severity == domain.SeverityCritical {
			w.Critical++
			g.critical++
		}
		g.severity += domain.SeverityWeight[rec.Severity]
		g.count++
		if g.firstSeen.IsZero() || rec.OccurredAt.Before(g.firstSeen) {
			g.firstSeen = rec.OccurredAt
		}
		if rec.OccurredAt.After(g.lastSeen) {
			g.lastSeen = rec.OccurredAt
		}
		if backfilledIDs[rec.ID] {
			g.backfill = true
		}
	}

	candidates := make([]domain.Candidate, 0, len(order))
	for _, key := range order {
		g := groups[key]
		stats := make([]domain.WindowStat, 0, len(g.windows))
		for _, w := range g.windows {
			stats = append(stats, *w)
		}
		sort.Slice(stats, func(i, j int) bool {
			return stats[i].WindowStart.Before(stats[j].WindowStart)
		})
		c := domain.Candidate{
			Key:        key,
			Windows:    stats,
			Count:      g.count,
			Critical:   g.critical,
			FirstSeen:  g.firstSeen,
			LastSeen:   g.lastSeen,
			Backfilled: g.backfill,
		}
		c.Score = a.score(c, g.severity)
		candidates = append(candidates, c)
	}

	sort.Slice(candidates, func(i, j int) bool {
		return less(candidates[i], candidates[j])
	})
	return candidates
}

func (a *Aggregator) score(c domain.Candidate, severitySum float64) float64 {
	coverage := float64(len(c.Windows))
	ageHours := a.cfg.Now.Sub(c.LastSeen.UTC()).Hours()
	if ageHours < 0 {
		ageHours = 0
	}
	recency := 2.0 / (1.0 + ageHours/24.0)
	score := severitySum + 0.5*coverage + recency
	return float64(int(score*1000+0.5)) / 1000
}

func less(x, y domain.Candidate) bool {
	if x.Score != y.Score {
		return x.Score > y.Score
	}
	if x.Key.DeviceID != y.Key.DeviceID {
		return x.Key.DeviceID < y.Key.DeviceID
	}
	if x.Key.BatchID != y.Key.BatchID {
		return x.Key.BatchID < y.Key.BatchID
	}
	if x.Key.Shift != y.Key.Shift {
		return x.Key.Shift < y.Key.Shift
	}
	return x.Key.FaultCode < y.Key.FaultCode
}

func keyOf(rec domain.LogRecord) domain.CandidateKey {
	return domain.CandidateKey{
		DeviceID:  rec.DeviceID,
		BatchID:   rec.BatchID,
		Shift:     rec.Shift,
		FaultCode: rec.FaultCode,
	}
}

// BatchFaultCounts returns the number of fault records attributed to each
// batch, used to spot anomalous batches that warrant a local mock replay.
func BatchFaultCounts(records []domain.LogRecord) map[string]int {
	counts := map[string]int{}
	for _, rec := range records {
		counts[rec.BatchID]++
	}
	return counts
}
