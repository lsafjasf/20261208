package analytics

import (
	"math"
	"slices"
	"strconv"

	"learninganalytics/internal/models"
)

// bandFor maps a score to a fixed ten-point band. Fixed bands (rather than
// data-derived ranges) prevent sparse groups from leaking their exact min/max.
func bandFor(score float64) string {
	lo := math.Floor(score/10) * 10
	if lo < 0 {
		lo = 0
	}
	hi := lo + 9
	if hi > 100 {
		hi = 100
	}
	return formatBand(lo, hi)
}

func formatBand(lo, hi float64) string {
	return strconv.Itoa(int(lo)) + "-" + strconv.Itoa(int(hi))
}

// mean computes an arithmetic mean.
func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, value := range values {
		sum += value
	}
	return sum / float64(len(values))
}

// aggregateWeakTopics builds role-safe aggregate weak points. Only topics hit
// by at least SparseThreshold individuals are reported for a sparse cohort,
// so the output cannot be traced back to a single person.
func aggregateWeakTopics(records []models.StudentRecord, sparse bool) []models.TopicGap {
	sums := make(map[string]float64)
	hits := make(map[string]int)
	for _, record := range records {
		for topic, gap := range record.WeakTopics {
			if gap <= 0 {
				continue
			}
			sums[topic] += gap
			hits[topic]++
		}
	}
	gaps := make([]models.TopicGap, 0, len(sums))
	for topic, sum := range sums {
		studentsHit := hits[topic]
		if sparse && studentsHit < SparseThreshold {
			continue
		}
		gaps = append(gaps, models.TopicGap{
			Topic:       topic,
			AverageGap:  math.Round(sum/float64(studentsHit)*100) / 100,
			StudentsHit: studentsHit,
		})
	}
	slices.SortFunc(gaps, func(a, b models.TopicGap) int {
		if a.AverageGap == b.AverageGap {
			if a.Topic < b.Topic {
				return -1
			}
			if a.Topic > b.Topic {
				return 1
			}
			return 0
		}
		if a.AverageGap > b.AverageGap {
			return -1
		}
		return 1
	})
	return gaps
}
