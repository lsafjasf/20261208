// Package series models a time-ordered metric series whose points always
// carry provenance: a value is either observed or an estimate, never both in
// the same slot without a traceable provenance record.
package series

import (
	"fmt"
	"time"
)

// Provenance says where a point's value came from.
type Provenance string

const (
	// ProvenanceObserved marks a value measured upstream.
	ProvenanceObserved Provenance = "observed"
	// ProvenanceEstimated marks a value produced by an imputation method.
	ProvenanceEstimated Provenance = "estimated"
)

// Point is one timestamped slot of the series. Observed points leave
// EstimateID empty; estimated points reference the estimate that filled them.
type Point struct {
	Timestamp  time.Time  `json:"timestamp"`
	Value      float64    `json:"value"`
	Provenance Provenance `json:"provenance"`
	EstimateID string     `json:"estimate_id,omitempty"`
}

// IsObserved reports whether the slot holds a measured value.
func (p Point) IsObserved() bool { return p.Provenance == ProvenanceObserved }

// Sample is a raw upstream reading. A nil Value means the reading is missing.
type Sample struct {
	Timestamp time.Time
	Value     *float64
}

// Block describes one contiguous run of missing samples ("成块缺失").
type Block struct {
	ID        string    `json:"id"`
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	Positions []int     `json:"positions"`
	Length    int       `json:"length"`
}

// PatternReport is the saved description of the missingness pattern.
type PatternReport struct {
	MetricID      string    `json:"metric_id"`
	GeneratedAt   time.Time `json:"generated_at"`
	TotalSamples  int       `json:"total_samples"`
	MissingCount  int       `json:"missing_count"`
	ObservedCount int       `json:"observed_count"`
	BlockCount    int       `json:"block_count"`
	Blocks        []Block   `json:"blocks"`
}

// BuildPoints converts raw samples into provenance-tagged points. Missing
// samples start as zero-valued estimated slots with an empty EstimateID; an
// imputation pass is expected to fill them and record the estimate.
func BuildPoints(samples []Sample) []Point {
	points := make([]Point, len(samples))
	for i, sample := range samples {
		points[i] = Point{Timestamp: sample.Timestamp}
		if sample.Value == nil {
			points[i].Provenance = ProvenanceEstimated
			continue
		}
		points[i].Value = *sample.Value
		points[i].Provenance = ProvenanceObserved
	}
	return points
}

// DetectBlocks scans samples for contiguous missing runs and labels each run
// with a stable block id (B1, B2, ...) based on its order in the series.
func DetectBlocks(metricID string, samples []Sample, at time.Time) PatternReport {
	report := PatternReport{
		MetricID:     metricID,
		GeneratedAt:  at.UTC(),
		TotalSamples: len(samples),
		Blocks:       []Block{},
	}
	var run []int
	flush := func() {
		if len(run) == 0 {
			return
		}
		report.Blocks = append(report.Blocks, Block{
			ID:        fmt.Sprintf("B%d", report.BlockCount+1),
			Start:     samples[run[0]].Timestamp,
			End:       samples[run[len(run)-1]].Timestamp,
			Positions: append([]int(nil), run...),
			Length:    len(run),
		})
		report.BlockCount++
		report.MissingCount += len(run)
		run = nil
	}
	for i, sample := range samples {
		if sample.Value == nil {
			run = append(run, i)
			continue
		}
		flush()
		report.ObservedCount++
	}
	flush()
	return report
}
