package permissions

import (
	"errors"
	"testing"
	"time"

	"learninganalytics/internal/models"
)

type memoryAuthStore struct {
	events []models.AuthChangeEvent
}

func (m *memoryAuthStore) AppendAuthChange(e models.AuthChangeEvent) error {
	m.events = append(m.events, e)
	return nil
}

func (m *memoryAuthStore) ListAuthChanges() ([]models.AuthChangeEvent, error) {
	return m.events, nil
}

type fakeCache struct {
	allInvalidated  int
	userInvalidated []string
}

func (f *fakeCache) InvalidateAll() { f.allInvalidated++ }
func (f *fakeCache) InvalidateUser(userID string) {
	f.userInvalidated = append(f.userInvalidated, userID)
}

func TestRoleGranularityLimits(t *testing.T) {
	cases := []struct {
		role      models.Role
		allowed   []models.Granularity
		forbidden []models.Granularity
		export    bool
		detail    bool
	}{
		{
			role:    models.RoleAdmin,
			allowed: []models.Granularity{models.GranularityPeriod, models.GranularityGroup, models.GranularityStudent},
			export:  true,
			detail:  true,
		},
		{
			role:      models.RoleTeacher,
			allowed:   []models.Granularity{models.GranularityPeriod, models.GranularityGroup},
			forbidden: []models.Granularity{models.GranularityStudent},
			export:    true,
			detail:    false,
		},
		{
			role:      models.RoleStudent,
			allowed:   []models.Granularity{models.GranularityPeriod},
			forbidden: []models.Granularity{models.GranularityGroup, models.GranularityStudent},
			export:    false,
			detail:    false,
		},
	}
	for _, tc := range cases {
		perm, err := ForRole(tc.role)
		if err != nil {
			t.Fatalf("ForRole(%s): %v", tc.role, err)
		}
		for _, g := range tc.allowed {
			if !perm.AllowGranularity(g) {
				t.Errorf("%s should be allowed granularity %s", tc.role, g)
			}
		}
		for _, g := range tc.forbidden {
			if perm.AllowGranularity(g) {
				t.Errorf("%s must not reach granularity %s", tc.role, g)
			}
		}
		if perm.AllowExport() != tc.export {
			t.Errorf("%s export flag = %v, want %v", tc.role, perm.AllowExport(), tc.export)
		}
		if perm.AllowDrillDown() != tc.detail {
			t.Errorf("%s detail flag = %v, want %v", tc.role, perm.AllowDrillDown(), tc.detail)
		}
	}
}

func TestExportReAuthorizationAfterPermissionChange(t *testing.T) {
	cache := &fakeCache{}
	authStore := &memoryAuthStore{}
	users := []models.User{{ID: "u1", Name: "T", Role: models.RoleTeacher}}
	manager, err := NewManager(authStore, cache, users)
	if err != nil {
		t.Fatal(err)
	}

	grant, err := manager.GrantExport("u1", "exp1", "group:g1", time.Now())
	if err != nil {
		t.Fatalf("GrantExport: %v", err)
	}
	if _, err := manager.VerifyExport("u1", "exp1"); err != nil {
		t.Fatalf("fresh export should verify: %v", err)
	}

	if err := manager.ChangeRole("u-admin", "u1", models.RoleStudent, time.Now(), "review"); err != nil {
		t.Fatalf("ChangeRole: %v", err)
	}

	if _, err := manager.VerifyExport("u1", "exp1"); !errors.Is(err, ErrStaleExport) {
		t.Fatalf("old export must be stale after permission change, got %v", err)
	}

	perm, version, _ := manager.Permission("u1")
	if version == grant.PermVersion {
		t.Fatal("permission version must increase after change")
	}
	if perm.AllowExport() {
		t.Fatal("demoted teacher must lose export permission")
	}
	if len(authStore.events) != 1 || authStore.events[0].NewVersion != version {
		t.Fatalf("authorization change must be recorded, got %+v", authStore.events)
	}
	if len(cache.userInvalidated) != 1 || cache.userInvalidated[0] != "u1" {
		t.Fatalf("permission change must invalidate the user cache, got %+v", cache.userInvalidated)
	}
}

func TestChangeRoleInvalidatesOnlyAffectedUser(t *testing.T) {
	cache := &fakeCache{}
	manager, err := NewManager(&memoryAuthStore{}, cache,
		[]models.User{{ID: "u1", Role: models.RoleTeacher}, {ID: "u2", Role: models.RoleTeacher}})
	if err != nil {
		t.Fatal(err)
	}

	if err := manager.ChangeRole("u-admin", "u1", models.RoleStudent, time.Now(), ""); err != nil {
		t.Fatal(err)
	}
	if len(cache.userInvalidated) != 1 || cache.userInvalidated[0] != "u1" {
		t.Fatalf("only the affected user's cache must be invalidated, got %+v", cache.userInvalidated)
	}
}
