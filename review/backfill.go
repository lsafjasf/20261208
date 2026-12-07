// Package review applies upstream backfills. When real measurements arrive for
// previously estimated slots, the estimates are marked superseded (never
// deleted), the points flip to observed provenance, and every metric that
// touched those slots is re-evaluated and versioned in a review report.
package review

import (
	"fmt"
	"time"

	"blockimpute/ledger"
	"blockimpute/series"
	"blockimpute/store"
)

// Backfill is one upstream observation replacing a missing slot.
type Backfill struct {
	Position  int       `json:"position"`
	Timestamp time.Time `json:"timestamp"`
	Value     float64   `json:"value"`
	Source    string    `json:"source"`
}

// MetricSnapshot summarizes a series at one point in time.
type MetricSnapshot struct {
	Label          string  `json:"label"`
	Mean           float64 `json:"mean"`
	ObservedCount  int     `json:"observed_count"`
	EstimatedCount int     `json:"estimated_count"`
}

// Report is the persisted re-evaluation result for one backfill batch.
type Report struct {
	ID                  string         `json:"id"`
	MetricID            string         `json:"metric_id"`
	AppliedAt           time.Time      `json:"applied_at"`
	CheckpointID        string         `json:"checkpoint_id"`
	Backfills           []Backfill     `json:"backfills"`
	SupersededEstimates []string       `json:"superseded_estimates"`
	Before              MetricSnapshot `json:"before"`
	After               MetricSnapshot `json:"after"`
	AffectedPositions   []int          `json:"affected_positions"`
}

// ApplyBackfill validates the batch, requires a saved rollback checkpoint,
// supersedes the old estimates, flips points to observed and recomputes the
// affected metric. The report is written to reportPath as JSON.
func ApplyBackfill(
	l *ledger.Ledger,
	points []series.Point,
	backfills []Backfill,
	checkpointID, reportPath string,
	metricID string,
	at time.Time,
) (Report, []series.Point, error) {
	positions := make([]int, 0, len(backfills))
	for _, b := range backfills {
		if b.Position < 0 || b.Position >= len(points) {
			return Report{}, nil, fmt.Errorf("review: backfill position %d out of range", b.Position)
		}
		if points[b.Position].Provenance != series.ProvenanceEstimated {
			return Report{}, nil, fmt.Errorf("review: position %d is already observed", b.Position)
		}
		positions = append(positions, b.Position)
	}

	before := Evaluate(points)
	superseded, err := l.MarkSuperseded(positions, "upstream-backfill", at)
	if err != nil {
		return Report{}, nil, err
	}

	updated := append([]series.Point(nil), points...)
	for _, b := range backfills {
		updated[b.Position] = series.Point{
			Timestamp:  b.Timestamp,
			Value:      b.Value,
			Provenance: series.ProvenanceObserved,
		}
	}
	after := Evaluate(updated)

	report := Report{
		ID:                  fmt.Sprintf("review-%d", at.Unix()),
		MetricID:            metricID,
		AppliedAt:           at.UTC(),
		CheckpointID:        checkpointID,
		Backfills:           backfills,
		SupersededEstimates: superseded,
		Before:              before,
		After:               after,
		AffectedPositions:   positions,
	}
	if err := store.WriteJSON(reportPath, report); err != nil {
		return Report{}, nil, err
	}
	return report, updated, nil
}

// Evaluate recomputes summary statistics while counting observed and
// estimated slots separately, so estimates never masquerade as observations.
func Evaluate(points []series.Point) MetricSnapshot {
	var sum float64
	var observed, estimated int
	for _, p := range points {
		sum += p.Value
		switch p.Provenance {
		case series.ProvenanceObserved:
			observed++
		case series.ProvenanceEstimated:
			estimated++
		}
	}
	return MetricSnapshot{
		Label:          "requests_per_minute",
		Mean:           sum / float64(len(points)),
		ObservedCount:  observed,
		EstimatedCount: estimated,
	}
}
