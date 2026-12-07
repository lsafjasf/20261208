package review

import (
	cryptoRand "crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	randv2 "math/rand/v2"
	"sort"
	"time"
)

type Service struct {
	store *Store
	now   func() time.Time
}

func NewService(root string) *Service {
	return &Service{
		store: NewStore(root),
		now:   time.Now,
	}
}

func (s *Service) Store() *Store {
	return s.store
}

type AddCardInput struct {
	ID              string
	CourseID        string
	Title           string
	Mastery         float64
	DueDate         string
	Deadline        string
	EstimateMinutes int
}

type CompleteInput struct {
	TaskID         string
	Date           string
	DurationMinute int
	MasteryChange  float64
}

type LockInput struct {
	TaskID    string
	StartDate string
	EndDate   string
	Reason    string
}

func (s *Service) Init(defaultCapacity int) (*State, error) {
	if err := s.store.Reset(defaultCapacity); err != nil {
		return nil, err
	}
	return s.store.Ensure(defaultCapacity)
}

func (s *Service) Ensure(defaultCapacity int) (*State, error) {
	return s.store.Ensure(defaultCapacity)
}

func (s *Service) loadState() (*State, error) {
	state, ok, err := s.store.LoadState()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("repository is not initialized; run `reviewloop init` or `reviewloop seed`")
	}
	return state, nil
}

func (s *Service) saveState(state *State) error {
	sortState(state)
	return s.store.SaveState(state)
}

func (s *Service) CreateCourse(id, name string) (*Course, error) {
	state, err := s.loadState()
	if err != nil {
		return nil, err
	}
	if id == "" {
		id = newID("course")
	}
	if name == "" {
		return nil, errors.New("course name is required")
	}
	if findCourse(state, id) != nil {
		return nil, fmt.Errorf("course %q already exists", id)
	}
	course := Course{ID: id, Name: name, CreatedAt: s.now().UTC()}
	state.Courses = append(state.Courses, course)
	if err := s.saveState(state); err != nil {
		return nil, err
	}
	return &course, nil
}

func (s *Service) AddCard(input AddCardInput) (*Card, *Task, error) {
	state, err := s.loadState()
	if err != nil {
		return nil, nil, err
	}
	if input.ID == "" {
		input.ID = newID("card")
	}
	if input.Title == "" {
		return nil, nil, errors.New("card title is required")
	}
	if findCard(state, input.ID) != nil {
		return nil, nil, fmt.Errorf("card %q already exists", input.ID)
	}
	if findCourse(state, input.CourseID) == nil {
		return nil, nil, fmt.Errorf("course %q does not exist", input.CourseID)
	}
	if input.DueDate == "" {
		input.DueDate = s.today()
	}
	if !IsDate(input.DueDate) {
		return nil, nil, fmt.Errorf("invalid due date %q", input.DueDate)
	}
	if input.Deadline == "" {
		input.Deadline = AddDays(input.DueDate, 7)
	}
	if !IsDate(input.Deadline) {
		return nil, nil, fmt.Errorf("invalid deadline %q", input.Deadline)
	}
	if input.Deadline < input.DueDate {
		return nil, nil, errors.New("deadline cannot be earlier than due date")
	}
	input.Mastery = clampMastery(input.Mastery)
	if input.EstimateMinutes <= 0 {
		input.EstimateMinutes = 15
	}
	now := s.now().UTC()
	card := Card{
		ID:        input.ID,
		CourseID:  input.CourseID,
		Title:     input.Title,
		Mastery:   input.Mastery,
		CreatedAt: now,
		UpdatedAt: now,
	}
	task := Task{
		ID:              newID("task"),
		CardID:          card.ID,
		CourseID:        card.CourseID,
		DueDate:         input.DueDate,
		Deadline:        input.Deadline,
		EstimateMinutes: input.EstimateMinutes,
		Status:          TaskPending,
		CreatedAt:       now,
	}
	state.Cards = append(state.Cards, card)
	state.Tasks = append(state.Tasks, task)
	if err := s.saveState(state); err != nil {
		return nil, nil, err
	}
	return &card, &task, nil
}

func (s *Service) Complete(input CompleteInput) (*Task, *Task, error) {
	state, err := s.loadState()
	if err != nil {
		return nil, nil, err
	}
	index := findTaskIndex(state, input.TaskID)
	if index < 0 {
		return nil, nil, fmt.Errorf("task %q not found", input.TaskID)
	}
	task := &state.Tasks[index]
	if task.Status != TaskPending {
		return nil, nil, fmt.Errorf("task %s is %s, only pending tasks can be completed", task.ID, task.Status)
	}
	cardIndex := findCardIndex(state, task.CardID)
	if cardIndex < 0 {
		return nil, nil, fmt.Errorf("card %q not found", task.CardID)
	}
	card := &state.Cards[cardIndex]
	date := input.Date
	if date == "" {
		date = task.PlannedDate
	}
	if date == "" {
		date = s.today()
	}
	if !IsDate(date) {
		return nil, nil, fmt.Errorf("invalid completion date %q", date)
	}
	duration := input.DurationMinute
	if duration <= 0 {
		duration = task.EstimateMinutes
	}
	now := s.now().UTC()
	before := card.Mastery
	after := clampMastery(before + input.MasteryChange)
	card.Mastery = after
	card.UpdatedAt = now
	task.Status = TaskCompleted
	task.CompletedDate = date
	task.CompletedAt = &now
	task.PlannedDate = date
	state.Events = append(state.Events, ReviewEvent{
		ID:             newID("event"),
		Kind:           EventCompleted,
		TaskID:         task.ID,
		CardID:         card.ID,
		Date:           date,
		At:             now,
		DurationMinute: duration,
		MasteryBefore:  before,
		MasteryAfter:   after,
	})

	interval := SpacedIntervalDays(after)
	nextDue := AddDays(date, interval)
	nextTask := Task{
		ID:              newID("task"),
		CardID:          card.ID,
		CourseID:        card.CourseID,
		DueDate:         nextDue,
		Deadline:        AddDays(nextDue, 7),
		EstimateMinutes: task.EstimateMinutes,
		Status:          TaskPending,
		CreatedAt:       now,
	}
	state.Tasks = append(state.Tasks, nextTask)
	if err := s.saveState(state); err != nil {
		return nil, nil, err
	}
	return task, &nextTask, nil
}

func (s *Service) Cancel(taskID, reason string) (*Task, error) {
	state, err := s.loadState()
	if err != nil {
		return nil, err
	}
	index := findTaskIndex(state, taskID)
	if index < 0 {
		return nil, fmt.Errorf("task %q not found", taskID)
	}
	task := &state.Tasks[index]
	if task.Status != TaskPending {
		return nil, fmt.Errorf("task %s is %s, only pending tasks can be cancelled", task.ID, task.Status)
	}
	if reason == "" {
		reason = "cancelled by user"
	}
	now := s.now().UTC()
	task.Status = TaskCancelled
	task.CancelledAt = &now
	task.CancelReason = reason
	state.Events = append(state.Events, ReviewEvent{
		ID:     newID("event"),
		Kind:   EventCancelled,
		TaskID: task.ID,
		CardID: task.CardID,
		Date:   s.today(),
		At:     now,
		Note:   reason,
	})
	if err := s.saveState(state); err != nil {
		return nil, err
	}
	if err := s.removeTaskFromPlans(task.ID); err != nil {
		return nil, err
	}
	return task, nil
}

func (s *Service) Lock(input LockInput) (*Task, error) {
	state, err := s.loadState()
	if err != nil {
		return nil, err
	}
	index := findTaskIndex(state, input.TaskID)
	if index < 0 {
		return nil, fmt.Errorf("task %q not found", input.TaskID)
	}
	task := &state.Tasks[index]
	if task.Status != TaskPending {
		return nil, fmt.Errorf("task %s is %s, only pending tasks can be locked", task.ID, task.Status)
	}
	if input.StartDate == "" {
		if task.PlannedDate != "" {
			input.StartDate = task.PlannedDate
		} else {
			input.StartDate = MaxDate(s.today(), task.DueDate)
		}
	}
	if input.EndDate == "" {
		input.EndDate = input.StartDate
	}
	if !IsDate(input.StartDate) || !IsDate(input.EndDate) {
		return nil, errors.New("lock dates must use YYYY-MM-DD")
	}
	if input.EndDate < input.StartDate {
		return nil, errors.New("lock end date cannot be earlier than start date")
	}
	if input.Reason == "" {
		input.Reason = "manual lock"
	}
	now := s.now().UTC()
	task.Lock = &LockWindow{
		StartDate: input.StartDate,
		EndDate:   input.EndDate,
		Reason:    input.Reason,
		LockedAt:  now,
	}
	task.PlannedDate = input.StartDate
	if err := s.saveState(state); err != nil {
		return nil, err
	}
	return task, nil
}

func (s *Service) Unlock(taskID string) (*Task, error) {
	state, err := s.loadState()
	if err != nil {
		return nil, err
	}
	index := findTaskIndex(state, taskID)
	if index < 0 {
		return nil, fmt.Errorf("task %q not found", taskID)
	}
	state.Tasks[index].Lock = nil
	if err := s.saveState(state); err != nil {
		return nil, err
	}
	return &state.Tasks[index], nil
}

func (s *Service) RelaxCapacity(date string, minutes int, reason string) (*DailyPlan, error) {
	if !IsDate(date) {
		return nil, fmt.Errorf("invalid date %q", date)
	}
	if minutes <= 0 {
		return nil, errors.New("capacity extension must be positive")
	}
	if reason == "" {
		return nil, errors.New("a reason is required when requesting extra capacity")
	}
	state, err := s.loadState()
	if err != nil {
		return nil, err
	}
	plan, err := s.loadOrNewDay(state, date)
	if err != nil {
		return nil, err
	}
	plan.CapacityExtensions = append(plan.CapacityExtensions, CapacityExtension{
		Minutes:     minutes,
		Reason:      reason,
		RequestedAt: s.now().UTC(),
	})
	plan.EffectiveCapacityMinutes = effectiveCapacity(plan)
	plan.OverloadReasons = append(plan.OverloadReasons,
		fmt.Sprintf("capacity relaxed by %d min: %s", minutes, reason))
	if err := s.store.SaveDay(plan); err != nil {
		return nil, err
	}
	return plan, nil
}

func (s *Service) SetCapacity(date string, minutes int) (*DailyPlan, error) {
	if !IsDate(date) {
		return nil, fmt.Errorf("invalid date %q", date)
	}
	if minutes < 0 {
		return nil, errors.New("daily capacity cannot be negative")
	}
	state, err := s.loadState()
	if err != nil {
		return nil, err
	}
	plan, err := s.loadOrNewDay(state, date)
	if err != nil {
		return nil, err
	}
	plan.BaseCapacityMinutes = minutes
	plan.EffectiveCapacityMinutes = effectiveCapacity(plan)
	if err := s.store.SaveDay(plan); err != nil {
		return nil, err
	}
	return plan, nil
}

func (s *Service) MockMastery(cardID string, delta float64, date, note string) (*Card, error) {
	state, err := s.loadState()
	if err != nil {
		return nil, err
	}
	index := findCardIndex(state, cardID)
	if index < 0 {
		return nil, fmt.Errorf("card %q not found", cardID)
	}
	if math.IsNaN(delta) || math.IsInf(delta, 0) {
		return nil, errors.New("mastery delta must be a finite number")
	}
	if date == "" {
		date = s.today()
	}
	if !IsDate(date) {
		return nil, fmt.Errorf("invalid date %q", date)
	}
	card := &state.Cards[index]
	before := card.Mastery
	card.Mastery = clampMastery(before + delta)
	card.UpdatedAt = s.now().UTC()
	if note == "" {
		note = fmt.Sprintf("local mock applied %+.3f mastery drift", delta)
	}
	state.Events = append(state.Events, ReviewEvent{
		ID:            newID("event"),
		Kind:          EventMasteryChange,
		CardID:        card.ID,
		Date:          date,
		At:            s.now().UTC(),
		MasteryBefore: before,
		MasteryAfter:  card.Mastery,
		Note:          note,
	})
	if err := s.saveState(state); err != nil {
		return nil, err
	}
	return card, nil
}

func (s *Service) History(cardID string) ([]ReviewEvent, error) {
	state, err := s.loadState()
	if err != nil {
		return nil, err
	}
	if cardID != "" && findCard(state, cardID) == nil {
		return nil, fmt.Errorf("card %q not found", cardID)
	}
	events := make([]ReviewEvent, 0, len(state.Events))
	for _, event := range state.Events {
		if cardID == "" || event.CardID == cardID {
			events = append(events, event)
		}
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].Date == events[j].Date {
			return events[i].At.Before(events[j].At)
		}
		return events[i].Date < events[j].Date
	})
	return events, nil
}

func (s *Service) Catalog() (*State, error) {
	return s.loadState()
}

func (s *Service) MockWave(cardID string, start string, days int, seed uint64) ([]Card, error) {
	state, err := s.loadState()
	if err != nil {
		return nil, err
	}
	if !IsDate(start) {
		return nil, fmt.Errorf("invalid date %q", start)
	}
	if days < 1 {
		return nil, errors.New("days must be at least 1")
	}
	if cardID != "" && findCard(state, cardID) == nil {
		return nil, fmt.Errorf("card %q not found", cardID)
	}
	source := randv2.New(randv2.NewPCG(seed, seed+1))
	now := s.now().UTC()
	changed := make([]Card, 0)
	for i := range state.Cards {
		card := &state.Cards[i]
		if cardID != "" && card.ID != cardID {
			continue
		}
		for day := 0; day < days; day++ {
			before := card.Mastery
			drift := (source.Float64()*2 - 1) * 0.08
			card.Mastery = clampMastery(before + drift)
			card.UpdatedAt = now
			state.Events = append(state.Events, ReviewEvent{
				ID:            newID("event"),
				Kind:          EventMasteryChange,
				CardID:        card.ID,
				Date:          AddDays(start, day),
				At:            now,
				MasteryBefore: before,
				MasteryAfter:  card.Mastery,
				Note:          fmt.Sprintf("mock wave seed=%d; drift %+.3f", seed, card.Mastery-before),
			})
		}
		changed = append(changed, *card)
	}
	if err := s.saveState(state); err != nil {
		return nil, err
	}
	return changed, nil
}

func (s *Service) loadOrNewDay(state *State, date string) (*DailyPlan, error) {
	plan, ok, err := s.store.LoadDay(date)
	if err != nil {
		return nil, err
	}
	if ok {
		return plan, nil
	}
	return &DailyPlan{
		Date:                date,
		BaseCapacityMinutes: state.DefaultCapacityMinutes,
		Items:               []PlanItem{},
		GeneratedAt:         s.now().UTC(),
	}, nil
}

func (s *Service) removeTaskFromPlans(taskID string) error {
	dates, err := s.store.ListDays()
	if err != nil {
		return err
	}
	for _, date := range dates {
		plan, ok, err := s.store.LoadDay(date)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		filtered := plan.Items[:0]
		changed := false
		for _, item := range plan.Items {
			if item.TaskID == taskID {
				changed = true
				continue
			}
			filtered = append(filtered, item)
		}
		plan.Items = filtered
		if changed {
			plan.FrozenTaskIDs = removeString(plan.FrozenTaskIDs, taskID)
			if err := s.store.SaveDay(plan); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) today() string {
	return s.now().Format(DateLayout)
}

func newID(prefix string) string {
	buf := make([]byte, 6)
	if _, err := cryptoRand.Read(buf); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(buf)
}

func findCourse(state *State, id string) *Course {
	for i := range state.Courses {
		if state.Courses[i].ID == id {
			return &state.Courses[i]
		}
	}
	return nil
}

func findCard(state *State, id string) *Card {
	index := findCardIndex(state, id)
	if index < 0 {
		return nil
	}
	return &state.Cards[index]
}

func findCardIndex(state *State, id string) int {
	for i := range state.Cards {
		if state.Cards[i].ID == id {
			return i
		}
	}
	return -1
}

func findTaskIndex(state *State, id string) int {
	for i := range state.Tasks {
		if state.Tasks[i].ID == id {
			return i
		}
	}
	return -1
}

func sortState(state *State) {
	sort.Slice(state.Courses, func(i, j int) bool { return state.Courses[i].ID < state.Courses[j].ID })
	sort.Slice(state.Cards, func(i, j int) bool { return state.Cards[i].ID < state.Cards[j].ID })
	sort.Slice(state.Tasks, func(i, j int) bool {
		if state.Tasks[i].CreatedAt.Equal(state.Tasks[j].CreatedAt) {
			return state.Tasks[i].ID < state.Tasks[j].ID
		}
		return state.Tasks[i].CreatedAt.Before(state.Tasks[j].CreatedAt)
	})
	sort.Slice(state.Events, func(i, j int) bool {
		if state.Events[i].At.Equal(state.Events[j].At) {
			return state.Events[i].ID < state.Events[j].ID
		}
		return state.Events[i].At.Before(state.Events[j].At)
	})
}

func removeString(values []string, target string) []string {
	filtered := values[:0]
	for _, value := range values {
		if value != target {
			filtered = append(filtered, value)
		}
	}
	return filtered
}
