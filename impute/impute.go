// Package impute provides pluggable imputation methods. Every produced
// Estimate records the method name and method version, so older estimates
// keep advertising how they were computed even after a method upgrade.
package impute

import (
	"fmt"
	"time"

	"blockimpute/series"
)

// Estimate is one candidate value for a missing position. It is immutable
// once accepted: an upgraded method creates new estimates under a new version
// rather than rewriting an existing estimate row.
type Estimate struct {
	ID           string    `json:"id"`
	MetricID     string    `json:"metric_id"`
	BlockID      string    `json:"block_id"`
	Position     int       `json:"position"`
	Timestamp    time.Time `json:"timestamp"`
	Original     *float64  `json:"original"`
	Candidate    float64   `json:"candidate"`
	Method       string    `json:"method"`
	MethodVer    string    `json:"method_version"`
	GeneratedAt  time.Time `json:"generated_at"`
	Status       string    `json:"status"`
	SupersededBy string    `json:"superseded_by,omitempty"`
}

const (
	// StatusCandidate means the estimate is computed but not yet accepted.
	StatusCandidate = "candidate"
	// StatusAccepted means the estimate fills a series slot.
	StatusAccepted = "accepted"
	// StatusSuperseded means an upstream value or a newer version replaced it.
	StatusSuperseded = "superseded"
	// StatusRejected means a reviewer declined the candidate.
	StatusRejected = "rejected"
)

// Method is a named, versioned imputation strategy over a whole series.
type Method interface {
	Name() string
	Version() string
	// Estimate fills every position listed in the block with candidate values.
	Estimate(metricID string, samples []series.Sample, block series.Block, at time.Time) ([]Estimate, error)
}

func observedMean(samples []series.Sample) (float64, error) {
	var sum float64
	var count int
	for _, sample := range samples {
		if sample.Value != nil {
			sum += *sample.Value
			count++
		}
	}
	if count == 0 {
		return 0, fmt.Errorf("impute: no observed values to compute a mean")
	}
	return sum / float64(count), nil
}

func newEstimate(metricID string, m Method, block series.Block, position int, ts time.Time, candidate float64, at time.Time) Estimate {
	return Estimate{
		ID:          fmt.Sprintf("EST-%s-%s-p%02d", m.Version(), block.ID, position),
		MetricID:    metricID,
		BlockID:     block.ID,
		Position:    position,
		Timestamp:   ts,
		Original:    nil,
		Candidate:   candidate,
		Method:      m.Name(),
		MethodVer:   m.Version(),
		GeneratedAt: at.UTC(),
		Status:      StatusCandidate,
	}
}
