package analytics

import (
	"time"

	"learninganalytics/internal/models"
	"learninganalytics/internal/permissions"
)

// ResultStore persists interval results.
type ResultStore interface {
	AppendInterval(models.IntervalResult) error
	ListIntervals() ([]models.IntervalResult, error)
}

// Analyzer turns mock student records into permission-safe aggregations.
type Analyzer struct {
	records []models.StudentRecord
	store   ResultStore
	cache   *Cache
	now     func() time.Time
}

// NewAnalyzer wires records, the interval JSON store and the cache.
func NewAnalyzer(records []models.StudentRecord, store ResultStore, cache *Cache) *Analyzer {
	return &Analyzer{
		records: records,
		store:   store,
		cache:   cache,
		now:     time.Now,
	}
}

func (a *Analyzer) filter(groupID, period string) []models.StudentRecord {
	out := make([]models.StudentRecord, 0)
	for _, record := range a.records {
		if groupID != "" && record.GroupID != groupID {
			continue
		}
		if period != "" && record.Period != period {
			continue
		}
		out = append(out, record)
	}
	return out
}

// Aggregate computes one result. Sparse cohorts only expose a coarse band;
// exact mean/bounds and any drill-down are withheld regardless of role.
func (a *Analyzer) Aggregate(requester models.User, perm permissions.Permission,
	permVersion int64, granularity models.Granularity, groupID, period string,
) (models.IntervalResult, error) {
	key := cacheKey{
		userID:      requester.ID,
		granularity: granularity,
		groupID:     groupID,
		period:      period,
		permVersion: permVersion,
	}
	if cached, ok := a.cache.Get(key); ok {
		return cached, nil
	}

	records := a.filter(groupID, period)
	sparse := len(records) < SparseThreshold
	result := models.IntervalResult{
		At:          a.now().UTC(),
		RequesterID: requester.ID,
		Period:      period,
		GroupID:     groupID,
		Granularity: granularity,
		SampleSize:  len(records),
		Sparse:      sparse,
	}

	if sparse {
		result.Band = dominantBand(records)
		result.WeakTopics = aggregateWeakTopics(records, true)
		result.DrillDown = nil
	} else {
		scores := make([]float64, 0, len(records))
		for _, record := range records {
			scores = append(scores, record.Score)
		}
		meanValue := mean(scores)
		lower := minScore(scores)
		upper := maxScore(scores)
		result.Mean = &meanValue
		result.Lower = &lower
		result.Upper = &upper
		result.WeakTopics = aggregateWeakTopics(records, false)
		if perm.AllowDrillDown() && granularity == models.GranularityStudent {
			result.DrillDown = drillDown(records)
		}
	}

	if err := a.store.AppendInterval(result); err != nil {
		return models.IntervalResult{}, err
	}
	a.cache.Put(key, result)
	return result, nil
}

// dominantBand returns the most frequent fixed band in the cohort. Only the
// band label is exposed, never individual scores.
func dominantBand(records []models.StudentRecord) string {
	counts := make(map[string]int)
	for _, record := range records {
		counts[bandFor(record.Score)]++
	}
	best := ""
	bestCount := -1
	for band, count := range counts {
		if count > bestCount || (count == bestCount && band < best) {
			best = band
			bestCount = count
		}
	}
	return best
}

// drillDown builds per-student detail. It is only ever populated for roles
// with explicit detail permission and never for sparse cohorts.
type studentDetail struct {
	StudentID  string             `json:"studentId"`
	Score      float64            `json:"score"`
	WeakTopics map[string]float64 `json:"weakTopics"`
}

func drillDown(records []models.StudentRecord) []studentDetail {
	details := make([]studentDetail, 0, len(records))
	for _, record := range records {
		details = append(details, studentDetail{
			StudentID:  record.StudentID,
			Score:      record.Score,
			WeakTopics: record.WeakTopics,
		})
	}
	return details
}

func minScore(values []float64) float64 {
	m := values[0]
	for _, value := range values[1:] {
		if value < m {
			m = value
		}
	}
	return m
}

func maxScore(values []float64) float64 {
	m := values[0]
	for _, value := range values[1:] {
		if value > m {
			m = value
		}
	}
	return m
}
