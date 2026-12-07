package service

import (
	"errors"
	"testing"

	"learninganalytics/internal/analytics"
	"learninganalytics/internal/models"
	"learninganalytics/internal/permissions"
	"learninganalytics/internal/store"
)

func newTestService(t *testing.T) (*Service, *store.JSONStore, *analytics.Cache, map[string]models.User) {
	t.Helper()
	fileStore, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { _ = fileStore.Close() })

	cache := analytics.NewCache()
	manager, err := permissions.NewManager(fileStore, cache, analytics.MockUsers())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	analyzer := analytics.NewAnalyzer(analytics.MockRecords(), fileStore, cache)
	svc := New(manager, analyzer, fileStore)

	users := make(map[string]models.User)
	for _, user := range analytics.MockUsers() {
		users[user.ID] = user
	}
	return svc, fileStore, cache, users
}

func TestSparseGroupIntervalOnlyAndNoDrillDown(t *testing.T) {
	svc, _, _, users := newTestService(t)
	teacher := users["u-teacher"]

	result, err := svc.Query(teacher, models.GranularityGroup, "g-small-a", "2026-Q1")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if !result.Sparse || result.Mean != nil || result.DrillDown != nil {
		t.Fatalf("sparse group must expose band only, got %+v", result)
	}

	// Detail access is judged independently and denied for teachers.
	if _, err := svc.DrillDown(teacher, "g-small-a", "2026-Q1"); !errors.Is(err, permissions.ErrDenied) {
		t.Fatalf("teacher drill-down must be denied, got %v", err)
	}

	// Even an admin cannot obtain drill-down for a sparse cohort.
	admin := users["u-admin"]
	adminResult, err := svc.DrillDown(admin, "g-small-a", "2026-Q1")
	if err != nil {
		t.Fatalf("admin drill-down: %v", err)
	}
	if adminResult.DrillDown != nil || !adminResult.Sparse {
		t.Fatalf("sparse cohort must withhold detail even for admins, got %+v", adminResult)
	}
}

func TestRoleGranularityEnforcedAndAudited(t *testing.T) {
	svc, fileStore, _, users := newTestService(t)
	student := users["u-student"]

	if _, err := svc.Query(student, models.GranularityGroup, "g-big", "2026-Q1"); !errors.Is(err, permissions.ErrDenied) {
		t.Fatalf("student must be denied group granularity, got %v", err)
	}
	trail, err := fileStore.ListAccess()
	if err != nil {
		t.Fatal(err)
	}
	last := trail[len(trail)-1]
	if last.Allowed || last.Reason == "" {
		t.Fatalf("denied access must be recorded with a reason, got %+v", last)
	}
}

func TestExportReAuthorizationAndCacheInvalidation(t *testing.T) {
	svc, fileStore, cache, users := newTestService(t)
	teacher := users["u-teacher"]
	admin := users["u-admin"]

	if _, err := svc.AuthorizeExport(users["u-student"], "exp-x", "p"); !errors.Is(err, permissions.ErrDenied) {
		t.Fatalf("student export must be denied, got %v", err)
	}
	if _, err := svc.AuthorizeExport(teacher, "exp-1", "group:g-big"); err != nil {
		t.Fatalf("teacher export: %v", err)
	}
	if err := svc.UseExport(teacher, "exp-1"); err != nil {
		t.Fatalf("fresh export should be usable: %v", err)
	}

	// Prime the cache, then change permissions.
	if _, err := svc.Query(teacher, models.GranularityGroup, "g-big", "2026-Q1"); err != nil {
		t.Fatal(err)
	}
	before := cache.Len()
	if before == 0 {
		t.Fatal("expected a primed cache entry")
	}
	if err := svc.ChangeRole(admin, teacher.ID, models.RoleStudent, "review"); err != nil {
		t.Fatalf("ChangeRole: %v", err)
	}
	if cache.Len() != before-1 {
		t.Fatalf("permission change must invalidate the user's cache, before=%d after=%d",
			before, cache.Len())
	}

	if err := svc.UseExport(teacher, "exp-1"); !errors.Is(err, permissions.ErrStaleExport) {
		t.Fatalf("old export must require re-authorization, got %v", err)
	}
	if _, err := svc.Query(teacher, models.GranularityGroup, "g-big", "2026-Q1"); !errors.Is(err, permissions.ErrDenied) {
		t.Fatalf("demoted user must lose group access, got %v", err)
	}

	authEvents, err := fileStore.ListAuthChanges()
	if err != nil || len(authEvents) != 1 {
		t.Fatalf("authorization change must be persisted, got %v %+v", err, authEvents)
	}
}

func TestAccessTrailIsImmutable(t *testing.T) {
	svc, fileStore, _, users := newTestService(t)
	teacher := users["u-teacher"]

	for range 3 {
		if _, err := svc.Query(teacher, models.GranularityPeriod, "", "2026-Q1"); err != nil {
			t.Fatal(err)
		}
	}
	trail, err := svc.AccessTrail()
	if err != nil || len(trail) != 3 {
		t.Fatalf("expected 3 trail entries, got %d (err=%v)", len(trail), err)
	}
	if err := fileStore.DeleteAccess(trail[0].Seq); !errors.Is(err, store.ErrImmutable) {
		t.Fatalf("deleting history must be rejected, got %v", err)
	}
	trail, _ = svc.AccessTrail()
	if len(trail) != 3 {
		t.Fatalf("history must remain intact after delete attempt, got %d", len(trail))
	}
}

func TestProgressPermissionAndSparseSuppression(t *testing.T) {
	svc, _, _, users := newTestService(t)

	// Students cannot reach group-level progress.
	if _, err := svc.Progress(users["u-student"], "g-big", "2026-Q1", "2026-Q2"); !errors.Is(err, permissions.ErrDenied) {
		t.Fatalf("student progress must be denied, got %v", err)
	}

	teacher := users["u-teacher"]
	large, err := svc.Progress(teacher, "g-big", "2026-Q1", "2026-Q2")
	if err != nil {
		t.Fatalf("teacher progress: %v", err)
	}
	if large.Sparse || large.AverageDelta == nil {
		t.Fatalf("large cohort progress must carry an exact delta, got %+v", large)
	}

	sparse, err := svc.Progress(teacher, "g-small-a", "2026-Q1", "2026-Q2")
	if err != nil {
		t.Fatalf("sparse progress: %v", err)
	}
	if !sparse.Sparse || sparse.AverageDelta != nil {
		t.Fatalf("sparse progress must hide the exact delta, got %+v", sparse)
	}
}
