package mockdata_test

import (
	"reflect"
	"testing"
	"time"

	"contribution/internal/domain"
	"contribution/internal/mockdata"
)

func TestGenerateActivitiesIsLocalDeterministicAndAnonymous(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	plans := []mockdata.ActivityPlan{{
		MemberID: "m-1", TaskID: "t-1",
		Commits: 4, Comments: 2, Meetings: 1,
	}}
	first := mockdata.GenerateActivities(99, start, plans)
	second := mockdata.GenerateActivities(99, start, plans)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("same seed and plans must produce identical activity records")
	}
	if len(first) != 7 {
		t.Fatalf("activities = %d, want 7", len(first))
	}

	seen := map[string]bool{}
	kinds := map[domain.ActivityKind]bool{}
	for _, activity := range first {
		if activity.ID == "" || seen[activity.ID] {
			t.Fatalf("activity id is missing or duplicated: %q", activity.ID)
		}
		seen[activity.ID] = true
		if !activity.Anonymous || activity.AnonymousAs == "" {
			t.Fatalf("activity %q is not anonymized", activity.ID)
		}
		if activity.Source != "local-mock" {
			t.Fatalf("activity source = %q, want local-mock", activity.Source)
		}
		if activity.MemberID != "m-1" || activity.TaskID != "t-1" {
			t.Fatal("internal identifiers must remain linkable")
		}
		if activity.OccurredAt.Before(start) || activity.OccurredAt.After(start.Add(72*time.Hour)) {
			t.Fatalf("activity timestamp outside local mock window: %s", activity.OccurredAt)
		}
		kinds[activity.Kind] = true
	}
	for _, kind := range []domain.ActivityKind{
		domain.ActivityCommit, domain.ActivityComment, domain.ActivityMeeting,
	} {
		if !kinds[kind] {
			t.Fatalf("mock did not generate activity kind %q", kind)
		}
	}
}

func TestDifferentSeedsProduceDifferentActivityRecords(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	plans := []mockdata.ActivityPlan{{
		MemberID: "m-1", TaskID: "t-1", Commits: 3,
	}}
	first := mockdata.GenerateActivities(1, start, plans)
	second := mockdata.GenerateActivities(2, start, plans)
	if reflect.DeepEqual(first, second) {
		t.Fatal("different seeds should vary timestamps or aliases")
	}
}
