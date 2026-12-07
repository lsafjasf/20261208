package review

import "testing"

func TestCompletionCreatesNextSpacedReview(t *testing.T) {
	service := testService(t, 30)
	today := service.today()
	task := addTestCard(t, service, "card-spacing", "间隔复习", 0.5, today, AddDays(today, 2), 10)
	completed, next, err := service.Complete(CompleteInput{
		TaskID: task.ID, Date: today, DurationMinute: 10, MasteryChange: 0.05,
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if completed.Status != TaskCompleted {
		t.Fatalf("completed task status = %q", completed.Status)
	}
	if next.Status != TaskPending || next.CardID != task.CardID {
		t.Fatalf("next task not pending for the same card: %#v", next)
	}
	if want := AddDays(today, 3); next.DueDate != want {
		t.Fatalf("next due date = %s, want %s for mastery 0.55", next.DueDate, want)
	}
}

func TestMockWaveProducesDeterministicDailyMasteryEvents(t *testing.T) {
	service := testService(t, 30)
	today := service.today()
	card, _, err := service.AddCard(AddCardInput{
		ID:              "card-mock",
		CourseID:        "course",
		Title:           "波动卡片",
		Mastery:         0.5,
		DueDate:         AddDays(today, 3),
		Deadline:        AddDays(today, 8),
		EstimateMinutes: 10,
	})
	if err != nil {
		t.Fatalf("AddCard: %v", err)
	}
	changed, err := service.MockWave(card.ID, today, 4, 42)
	if err != nil {
		t.Fatalf("MockWave: %v", err)
	}
	if len(changed) != 1 {
		t.Fatalf("changed cards = %d, want 1", len(changed))
	}
	if changed[0].Mastery <= 0 || changed[0].Mastery >= 1 {
		t.Fatalf("mock mastery out of bounds: %f", changed[0].Mastery)
	}
	events, err := service.History(card.ID)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(events) != 4 {
		t.Fatalf("mock events = %d, want 4 daily events", len(events))
	}
	for i, event := range events {
		if event.Kind != EventMasteryChange {
			t.Fatalf("event %d kind = %q", i, event.Kind)
		}
		if want := AddDays(today, i); event.Date != want {
			t.Fatalf("event %d date = %s, want %s", i, event.Date, want)
		}
	}
}

func TestSetCapacityRetainsExtensions(t *testing.T) {
	service := testService(t, 30)
	today := service.today()
	if _, err := service.RelaxCapacity(today, 10, "临时加练"); err != nil {
		t.Fatalf("RelaxCapacity: %v", err)
	}
	day, err := service.SetCapacity(today, 45)
	if err != nil {
		t.Fatalf("SetCapacity: %v", err)
	}
	if day.BaseCapacityMinutes != 45 || day.EffectiveCapacityMinutes != 55 {
		t.Fatalf("base/effective capacity = %d/%d, want 45/55",
			day.BaseCapacityMinutes, day.EffectiveCapacityMinutes)
	}
	if len(day.CapacityExtensions) != 1 || day.CapacityExtensions[0].Minutes != 10 {
		t.Fatalf("extension was lost after changing base capacity: %#v", day.CapacityExtensions)
	}
}
