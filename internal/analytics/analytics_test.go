package analytics

import (
	"testing"

	"learninganalytics/internal/models"
	"learninganalytics/internal/permissions"
)

type memoryResultStore struct {
	results []models.IntervalResult
}

func (m *memoryResultStore) AppendInterval(r models.IntervalResult) error {
	m.results = append(m.results, r)
	return nil
}

func (m *memoryResultStore) ListIntervals() ([]models.IntervalResult, error) {
	return m.results, nil
}

func newTestAnalyzer() (*Analyzer, *memoryResultStore, *Cache) {
	store := &memoryResultStore{}
	cache := NewCache()
	return NewAnalyzer(MockRecords(), store, cache), store, cache
}

func adminPerm() permissions.Permission {
	perm, _ := permissions.ForRole(models.RoleAdmin)
	return perm
}

func TestSparseCohortReturnsBandOnly(t *testing.T) {
	analyzer, resultStore, _ := newTestAnalyzer()
	requester := models.User{ID: "u-admin", Role: models.RoleAdmin}

	result, err := analyzer.Aggregate(requester, adminPerm(), 1,
		models.GranularityGroup, "g-small-a", "2026-Q1")
	if err != nil {
		t.Fatalf("Aggregate: %v", err)
	}
	if !result.Sparse || result.SampleSize != 2 {
		t.Fatalf("expected sparse cohort of 2, got sparse=%v size=%d",
			result.Sparse, result.SampleSize)
	}
	if result.Band == "" {
		t.Fatal("sparse cohort must expose a band")
	}
	if result.Mean != nil || result.Lower != nil || result.Upper != nil {
		t.Fatalf("sparse cohort must not expose exact stats: %+v", result)
	}
	if result.DrillDown != nil {
		t.Fatal("sparse cohort must never carry drill-down detail")
	}
	if len(result.WeakTopics) != 0 {
		t.Fatalf("aggregate weak points below threshold must be suppressed, got %+v",
			result.WeakTopics)
	}
	if len(resultStore.results) != 1 || resultStore.results[0].Band != result.Band {
		t.Fatal("sparse interval result must be persisted")
	}
}

func TestLargeCohortExposesStatsAndProgress(t *testing.T) {
	analyzer, _, _ := newTestAnalyzer()
	requester := models.User{ID: "u-admin", Role: models.RoleAdmin}

	result, err := analyzer.Aggregate(requester, adminPerm(), 1,
		models.GranularityStudent, "g-big", "2026-Q1")
	if err != nil {
		t.Fatalf("Aggregate: %v", err)
	}
	if result.Sparse {
		t.Fatal("large cohort must not be sparse")
	}
	if result.Mean == nil || result.Lower == nil || result.Upper == nil {
		t.Fatalf("large cohort must expose exact stats: %+v", result)
	}
	if len(result.WeakTopics) == 0 {
		t.Fatal("large cohort must report aggregate weak points")
	}
	top := result.WeakTopics[0]
	if top.Topic != "algebra" {
		t.Fatalf("expected algebra to be the strongest weak point, got %s", top.Topic)
	}
	details, ok := result.DrillDown.([]studentDetail)
	if !ok || len(details) != result.SampleSize {
		t.Fatalf("admin with detail permission must get per-student detail, got %+v",
			result.DrillDown)
	}
}

func TestCacheKeyedByPermissionVersion(t *testing.T) {
	analyzer, _, cache := newTestAnalyzer()
	requester := models.User{ID: "u-teacher", Role: models.RoleTeacher}

	first, err := analyzer.Aggregate(requester, adminPerm(), 1,
		models.GranularityGroup, "g-big", "2026-Q1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := analyzer.Aggregate(requester, adminPerm(), 1,
		models.GranularityGroup, "g-big", "2026-Q1")
	if err != nil {
		t.Fatal(err)
	}
	if cache.Len() != 1 {
		t.Fatalf("identical request must hit cache, len=%d", cache.Len())
	}
	if first.At != second.At {
		t.Fatal("second call should return the cached entry")
	}

	// A new permission version is a distinct entry: old snapshot never served.
	if _, err := analyzer.Aggregate(requester, adminPerm(), 2,
		models.GranularityGroup, "g-big", "2026-Q1"); err != nil {
		t.Fatal(err)
	}
	if cache.Len() != 2 {
		t.Fatalf("new permission version must create a new cache entry, len=%d", cache.Len())
	}

	cache.InvalidateUser(requester.ID)
	if cache.Len() != 0 {
		t.Fatalf("permission change must invalidate the user's cache, len=%d", cache.Len())
	}
}
