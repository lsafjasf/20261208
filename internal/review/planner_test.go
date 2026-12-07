package review

import (
	"fmt"
	"testing"
	"time"
)

func testService(t *testing.T, capacity int) *Service {
	t.Helper()
	service := NewService(t.TempDir())
	fixedNow := time.Date(2026, 12, 8, 12, 0, 0, 0, time.Local)
	service.now = func() time.Time { return fixedNow }
	if _, err := service.Init(capacity); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if _, err := service.CreateCourse("course", "测试课程"); err != nil {
		t.Fatalf("CreateCourse: %v", err)
	}
	return service
}

func addTestCard(t *testing.T, service *Service, id, title string, mastery float64, due, deadline string, minutes int) *Task {
	t.Helper()
	_, task, err := service.AddCard(AddCardInput{
		ID:              id,
		CourseID:        "course",
		Title:           title,
		Mastery:         mastery,
		DueDate:         due,
		Deadline:        deadline,
		EstimateMinutes: minutes,
	})
	if err != nil {
		t.Fatalf("AddCard(%s): %v", id, err)
	}
	return task
}

func itemFor(plan DailyPlan, taskID string) (PlanItem, bool) {
	for _, item := range plan.Items {
		if item.TaskID == taskID {
			return item, true
		}
	}
	return PlanItem{}, false
}

func TestPlanPrioritizesMasteryWithinCapacity(t *testing.T) {
	service := testService(t, 15)
	today := service.today()
	lowMastery := addTestCard(t, service, "card-low", "低掌握度", 0.2, today, AddDays(today, 4), 15)
	addTestCard(t, service, "card-high", "高掌握度", 0.8, today, AddDays(today, 4), 15)

	result, err := service.Plan(today, 1)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	item, ok := itemFor(result.Plans[0], lowMastery.ID)
	if !ok {
		t.Fatalf("lower-mastery task %s should win the only slot", lowMastery.ID)
	}
	if item.State != ItemPlanned {
		t.Fatalf("scheduled item state = %q", item.State)
	}
}

func TestPlanPrioritizesImminentDeadline(t *testing.T) {
	service := testService(t, 15)
	today := service.today()
	addTestCard(t, service, "card-mastery", "掌握度压力", 0.2, today, AddDays(today, 5), 15)
	urgent := addTestCard(t, service, "card-deadline", "截止压力", 0.5, today, today, 15)

	result, err := service.Plan(today, 1)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if _, ok := itemFor(result.Plans[0], urgent.ID); !ok {
		t.Fatalf("same-day deadline task %s should outrank the later deadline", urgent.ID)
	}
}

func TestLockedReviewCannotBeEvictedByNewCourseWork(t *testing.T) {
	service := testService(t, 30)
	today := service.today()
	locked := addTestCard(t, service, "card-locked", "锁定复习", 0.6, today, AddDays(today, 2), 10)
	if _, err := service.Lock(LockInput{
		TaskID: locked.ID, StartDate: today, EndDate: today, Reason: "考试前必须保留",
	}); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	for i := 0; i < 5; i++ {
		addTestCard(t, service, fmt.Sprintf("card-new-%d", i), fmt.Sprintf("新增课程任务 %d", i),
			0.3, today, AddDays(today, 3), 20)
	}
	result, err := service.Plan(today, 2)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	item, ok := itemFor(result.Plans[0], locked.ID)
	if !ok || !item.Locked {
		t.Fatalf("locked task must stay in the first planned day, got %#v", item)
	}
	day, ok, err := service.Store().LoadDay(today)
	if err != nil || !ok {
		t.Fatalf("LoadDay: ok=%t err=%v", ok, err)
	}
	if len(day.Locks) == 0 || day.Locks[0].Reason != "考试前必须保留" {
		t.Fatalf("lock window was not persisted in daily JSON: %#v", day.Locks)
	}
}

func TestCompletedItemsAreFrozenAcrossReplans(t *testing.T) {
	service := testService(t, 30)
	today := service.today()
	completedTask := addTestCard(t, service, "card-done", "已完成复习", 0.5, today, AddDays(today, 2), 20)
	if _, _, err := service.Complete(CompleteInput{
		TaskID: completedTask.ID, Date: today, DurationMinute: 20, MasteryChange: 0.1,
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	addTestCard(t, service, "card-later", "新增任务", 0.4, today, AddDays(today, 3), 15)
	if _, err := service.Plan(today, 3); err != nil {
		t.Fatalf("first Plan: %v", err)
	}
	addTestCard(t, service, "card-extra", "重排后新增", 0.3, today, AddDays(today, 2), 10)
	result, err := service.Plan(today, 3)
	if err != nil {
		t.Fatalf("second Plan: %v", err)
	}
	item, ok := itemFor(result.Plans[0], completedTask.ID)
	if !ok {
		t.Fatalf("completed task %s disappeared after replanning", completedTask.ID)
	}
	if item.State != ItemCompleted || !item.Frozen {
		t.Fatalf("completed item must stay frozen, got state=%q frozen=%t", item.State, item.Frozen)
	}
}

func TestCancelOnlyChangesOneOccurrenceAndKeepsHistory(t *testing.T) {
	service := testService(t, 30)
	today := service.today()
	done := addTestCard(t, service, "card-history", "保留历史", 0.5, today, AddDays(today, 2), 10)
	cancelled := addTestCard(t, service, "card-cancel", "取消一次", 0.5, today, AddDays(today, 2), 10)
	if _, _, err := service.Complete(CompleteInput{
		TaskID: done.ID, Date: today, DurationMinute: 10, MasteryChange: 0.05,
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if _, err := service.Plan(today, 2); err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if _, err := service.Cancel(cancelled.ID, "临时请假"); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	events, err := service.History("")
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected completed + cancelled events, got %d", len(events))
	}
	var completedEvent, cancelledEvent *ReviewEvent
	for i := range events {
		switch events[i].Kind {
		case EventCompleted:
			completedEvent = &events[i]
		case EventCancelled:
			cancelledEvent = &events[i]
		}
	}
	if completedEvent == nil || completedEvent.MasteryAfter != 0.55 {
		t.Fatalf("completion history was disturbed: %#v", events)
	}
	if cancelledEvent == nil || cancelledEvent.Note != "临时请假" {
		t.Fatalf("cancel event missing reason: %#v", events)
	}
}

func TestCapacityRelaxationIsPersistedPerDay(t *testing.T) {
	service := testService(t, 20)
	today := service.today()
	addTestCard(t, service, "card-a", "任务甲", 0.4, today, AddDays(today, 2), 15)
	addTestCard(t, service, "card-b", "任务乙", 0.4, today, AddDays(today, 2), 15)
	if _, err := service.Plan(today, 1); err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if _, err := service.RelaxCapacity(today, 15, "今天有空档"); err != nil {
		t.Fatalf("RelaxCapacity: %v", err)
	}
	result, err := service.Plan(today, 1)
	if err != nil {
		t.Fatalf("Plan after relax: %v", err)
	}
	if got := result.Plans[0].EffectiveCapacityMinutes; got != 35 {
		t.Fatalf("effective capacity = %d, want 35", got)
	}
	if len(result.Plans[0].Items) != 2 {
		t.Fatalf("both tasks should fit after relaxation, got %d", len(result.Plans[0].Items))
	}
	day, ok, err := service.Store().LoadDay(today)
	if err != nil || !ok {
		t.Fatalf("LoadDay: ok=%t err=%v", ok, err)
	}
	if len(day.CapacityExtensions) != 1 || day.CapacityExtensions[0].Reason != "今天有空档" {
		t.Fatalf("capacity extension reason was not persisted: %#v", day.CapacityExtensions)
	}
}
