package analytics

import (
	"learninganalytics/internal/models"
)

// Progress compares two periods for the same scope. It returns the average
// period-over-period change plus the top aggregate weak points. When either
// period has fewer than SparseThreshold individuals, the exact delta is
// withheld and only a directional band comparison is returned, so the result
// cannot be reverse-engineered to a single person.
type Progress struct {
	GroupID      string            `json:"groupId"`
	FromPeriod   string            `json:"fromPeriod"`
	ToPeriod     string            `json:"toPeriod"`
	Sparse       bool              `json:"sparse"`
	FromBand     string            `json:"fromBand,omitempty"`
	ToBand       string            `json:"toBand,omitempty"`
	AverageDelta *float64          `json:"averageDelta,omitempty"`
	Direction    string            `json:"direction"`
	WeakTopics   []models.TopicGap `json:"weakTopics,omitempty"`
}

// Progress computes period-over-period progress for a group (or the whole
// dataset when groupID is empty).
func (a *Analyzer) Progress(groupID, fromPeriod, toPeriod string) Progress {
	fromRecords := a.filter(groupID, fromPeriod)
	toRecords := a.filter(groupID, toPeriod)
	sparse := len(fromRecords) < SparseThreshold || len(toRecords) < SparseThreshold

	fromScores := scoresOf(fromRecords)
	toScores := scoresOf(toRecords)
	progress := Progress{
		GroupID:    groupID,
		FromPeriod: fromPeriod,
		ToPeriod:   toPeriod,
		Sparse:     sparse,
	}

	if sparse {
		progress.FromBand = dominantBand(fromRecords)
		progress.ToBand = dominantBand(toRecords)
		progress.Direction = compareBands(progress.FromBand, progress.ToBand)
		progress.WeakTopics = aggregateWeakTopics(toRecords, true)
		return progress
	}

	fromMean := mean(fromScores)
	toMean := mean(toScores)
	delta := toMean - fromMean
	progress.AverageDelta = &delta
	switch {
	case delta > 0.5:
		progress.Direction = "improving"
	case delta < -0.5:
		progress.Direction = "declining"
	default:
		progress.Direction = "stable"
	}
	progress.WeakTopics = aggregateWeakTopics(toRecords, false)
	return progress
}

func scoresOf(records []models.StudentRecord) []float64 {
	scores := make([]float64, 0, len(records))
	for _, record := range records {
		scores = append(scores, record.Score)
	}
	return scores
}

// compareBands orders fixed ten-point bands by their lower bound.
func compareBands(from, to string) string {
	lower := func(band string) int {
		n := 0
		for i := 0; i < len(band) && band[i] >= '0' && band[i] <= '9'; i++ {
			n = n*10 + int(band[i]-'0')
		}
		return n
	}
	fromLower, toLower := lower(from), lower(to)
	switch {
	case toLower > fromLower:
		return "improving"
	case toLower < fromLower:
		return "declining"
	default:
		return "stable"
	}
}
