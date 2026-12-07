package review

import (
	"fmt"
	"sort"
)

type scheduleDay struct {
	date      string
	plan      *DailyPlan
	capacity  int
	committed int
	frozenIDs []string
}

type candidate struct {
	task *Task
	card *Card
}

func (s *Service) Plan(start string, days int) (*ScheduleResult, error) {
	dates, err := DateRange(start, days)
	if err != nil {
		return nil, err
	}
	state, err := s.loadState()
	if err != nil {
		return nil, err
	}
	end := dates[len(dates)-1]
	slots := make([]scheduleDay, 0, len(dates))
	for _, date := range dates {
		plan, ok, err := s.store.LoadDay(date)
		if err != nil {
			return nil, err
		}
		if !ok {
			plan = &DailyPlan{
				Date:                date,
				BaseCapacityMinutes: state.DefaultCapacityMinutes,
				Items:               []PlanItem{},
			}
		}
		plan.Overload = false
		plan.OverloadReasons = []string{}
		for _, extension := range plan.CapacityExtensions {
			plan.OverloadReasons = append(plan.OverloadReasons,
				fmt.Sprintf("capacity relaxed by %d min: %s", extension.Minutes, extension.Reason))
		}
		slot := scheduleDay{date: date, plan: plan, capacity: effectiveCapacity(plan)}
		slots = append(slots, slot)
	}

	cardByID := make(map[string]*Card, len(state.Cards))
	for i := range state.Cards {
		cardByID[state.Cards[i].ID] = &state.Cards[i]
	}

	for i := range slots {
		slot := &slots[i]
		frozen := frozenItems(slot.plan, state, slot.date, cardByID)
		slot.plan.Items = make([]PlanItem, 0, len(frozen))
		slot.frozenIDs = make([]string, 0, len(frozen))
		for _, item := range frozen {
			slot.plan.Items = append(slot.plan.Items, item)
			slot.frozenIDs = append(slot.frozenIDs, item.TaskID)
			slot.committed += item.EstimateMinutes
		}
		slot.plan.FrozenTaskIDs = append([]string(nil), slot.frozenIDs...)
	}

	fixed := make(map[string][]candidate)
	regular := make([]candidate, 0)
	for i := range state.Tasks {
		task := &state.Tasks[i]
		if task.Status != TaskPending {
			continue
		}
		card := cardByID[task.CardID]
		if card == nil {
			continue
		}
		if task.Lock != nil {
			date := task.Lock.StartDate
			if date < start {
				date = start
			}
			if date <= end {
				fixed[date] = append(fixed[date], candidate{task: task, card: card})
			}
			continue
		}
		if task.DueDate <= end {
			regular = append(regular, candidate{task: task, card: card})
		}
	}

	for i := range slots {
		slot := &slots[i]
		for _, entry := range fixed[slot.date] {
			item := makeItem(entry.task, entry.card)
			item.Locked = true
			item.Score = priorityScore(entry.task, entry.card, slot.date)
			slot.plan.Items = append(slot.plan.Items, item)
			slot.committed += item.EstimateMinutes
		}
	}

	assignments := make(map[string]string, len(regular))
	scheduled := make(map[string]bool, len(regular))
	for _, entry := range fixed {
		for _, item := range entry {
			assignments[item.task.ID] = maxDateString(item.task.Lock.StartDate, start)
		}
	}
	for i := range slots {
		slot := &slots[i]
		for {
			best := -1
			for j := range regular {
				entry := &regular[j]
				if scheduled[entry.task.ID] || entry.task.DueDate > slot.date {
					continue
				}
				if slot.capacity-slot.committed < entry.task.EstimateMinutes {
					continue
				}
				if best < 0 || betterCandidate(entry, &regular[best], slot.date) {
					best = j
				}
			}
			if best < 0 {
				break
			}
			entry := &regular[best]
			item := makeItem(entry.task, entry.card)
			item.Score = priorityScore(entry.task, entry.card, slot.date)
			slot.plan.Items = append(slot.plan.Items, item)
			slot.committed += item.EstimateMinutes
			scheduled[entry.task.ID] = true
			assignments[entry.task.ID] = slot.date
		}
	}

	for i := range slots {
		slot := &slots[i]
		slot.plan.Locks = lockSnapshots(state, slot.date)
		sortPlanItems(slot.plan.Items)
		sort.Slice(slot.plan.Locks, func(a, b int) bool {
			if slot.plan.Locks[a].StartDate == slot.plan.Locks[b].StartDate {
				return slot.plan.Locks[a].TaskID < slot.plan.Locks[b].TaskID
			}
			return slot.plan.Locks[a].StartDate < slot.plan.Locks[b].StartDate
		})
	}

	applyOverloadReasons(slots, regular, assignments, start, end)
	markLateItems(slots)
	for i := range slots {
		slots[i].plan.EffectiveCapacityMinutes = slots[i].capacity
		slots[i].plan.GeneratedAt = s.now().UTC()
		if err := s.store.SaveDay(slots[i].plan); err != nil {
			return nil, err
		}
	}

	for i := range state.Tasks {
		task := &state.Tasks[i]
		if task.Status != TaskPending {
			continue
		}
		if task.PlannedDate != "" && task.PlannedDate >= start && task.PlannedDate <= end {
			task.PlannedDate = ""
		}
		if date, ok := assignments[task.ID]; ok {
			task.PlannedDate = date
		}
	}
	if err := s.saveState(state); err != nil {
		return nil, err
	}
	result := &ScheduleResult{StartDate: start, Days: days}
	for i := range slots {
		result.Plans = append(result.Plans, *slots[i].plan)
	}
	return result, nil
}

func frozenItems(plan *DailyPlan, state *State, date string, cards map[string]*Card) []PlanItem {
	items := make([]PlanItem, 0)
	seen := make(map[string]bool)
	for _, item := range plan.Items {
		if item.State != ItemCompleted && !item.Frozen {
			continue
		}
		item.State = ItemCompleted
		item.Frozen = true
		if !seen[item.TaskID] {
			items = append(items, item)
			seen[item.TaskID] = true
		}
	}
	for i := range state.Tasks {
		task := &state.Tasks[i]
		if task.Status != TaskCompleted || task.CompletedDate != date || seen[task.ID] {
			continue
		}
		card := cards[task.CardID]
		if card == nil {
			continue
		}
		item := makeItem(task, card)
		item.State = ItemCompleted
		item.Frozen = true
		item.CompletedAt = task.CompletedAt
		item.Score = 0
		items = append(items, item)
		seen[task.ID] = true
	}
	return items
}

func makeItem(task *Task, card *Card) PlanItem {
	return PlanItem{
		TaskID:          task.ID,
		CardID:          card.ID,
		CourseID:        card.CourseID,
		Title:           card.Title,
		DueDate:         task.DueDate,
		Deadline:        task.Deadline,
		EstimateMinutes: task.EstimateMinutes,
		State:           ItemPlanned,
	}
}

func priorityScore(task *Task, card *Card, date string) float64 {
	score := (1 - clampMastery(card.Mastery)) * 100
	overdueDays := DaysBetween(task.DueDate, date)
	if overdueDays > 0 {
		if overdueDays > 30 {
			overdueDays = 30
		}
		score += float64(overdueDays * 4)
	}
	deadlineDays := DaysBetween(date, task.Deadline)
	switch {
	case deadlineDays <= 0:
		score += 80
		if deadlineDays < -30 {
			deadlineDays = -30
		}
		score += float64(-deadlineDays * 3)
	case deadlineDays == 1:
		score += 50
	case deadlineDays <= 3:
		score += 35
	case deadlineDays <= 7:
		score += 20
	case deadlineDays <= 14:
		score += 8
	}
	return score
}

func betterCandidate(left, right *candidate, date string) bool {
	leftScore := priorityScore(left.task, left.card, date)
	rightScore := priorityScore(right.task, right.card, date)
	if leftScore != rightScore {
		return leftScore > rightScore
	}
	if left.task.Deadline != right.task.Deadline {
		return left.task.Deadline < right.task.Deadline
	}
	if left.task.DueDate != right.task.DueDate {
		return left.task.DueDate < right.task.DueDate
	}
	if left.card.Mastery != right.card.Mastery {
		return left.card.Mastery < right.card.Mastery
	}
	return left.task.ID < right.task.ID
}

func lockSnapshots(state *State, date string) []LockSnapshot {
	locks := make([]LockSnapshot, 0)
	for i := range state.Tasks {
		task := &state.Tasks[i]
		if task.Lock == nil || task.Status == TaskCancelled {
			continue
		}
		if task.Lock.StartDate <= date && task.Lock.EndDate >= date {
			locks = append(locks, LockSnapshot{
				TaskID:    task.ID,
				CardID:    task.CardID,
				StartDate: task.Lock.StartDate,
				EndDate:   task.Lock.EndDate,
				Reason:    task.Lock.Reason,
				LockedAt:  task.Lock.LockedAt,
			})
		}
	}
	return locks
}

func applyOverloadReasons(slots []scheduleDay, pending []candidate, assignments map[string]string, start, end string) {
	for i := range slots {
		slot := &slots[i]
		available := slot.capacity
		if slot.committed > available {
			slot.plan.Overload = true
			slot.plan.OverloadReasons = append(slot.plan.OverloadReasons,
				fmt.Sprintf("frozen and locked reviews require %d min, exceeding daily capacity of %d min",
					slot.committed, available))
		}
	}

	for _, entry := range pending {
		if entry.task.Lock != nil {
			continue
		}
		dueDay := entry.task.DueDate
		if dueDay < start {
			dueDay = start
		}
		if dueDay > end {
			continue
		}
		assigned := assignments[entry.task.ID]
		if assigned == "" || assigned <= dueDay {
			continue
		}
		index := dayIndex(slots, dueDay)
		if index < 0 {
			continue
		}
		count := 0
		for _, other := range pending {
			if other.task.Lock != nil {
				continue
			}
			otherDue := other.task.DueDate
			if otherDue < start {
				otherDue = start
			}
			if otherDue == dueDay && assignments[other.task.ID] != "" && assignments[other.task.ID] > otherDue {
				count++
			}
		}
		reason := fmt.Sprintf("%d review(s) due %s were moved to later days because capacity was already committed",
			count, dueDay)
		slots[index].plan.Overload = true
		appendReason(slots[index].plan, reason)
	}

	missed := make([]candidate, 0)
	for _, entry := range pending {
		if assignments[entry.task.ID] == "" {
			missed = append(missed, entry)
		}
	}
	if len(missed) > 0 {
		minutes := 0
		for _, entry := range missed {
			minutes += entry.task.EstimateMinutes
		}
		last := &slots[len(slots)-1]
		last.plan.Overload = true
		appendReason(last.plan, fmt.Sprintf(
			"%d review(s), %d min, could not fit after %d day(s); request extra capacity or relax deadlines",
			len(missed), minutes, len(slots)))
	}
}

func markLateItems(slots []scheduleDay) {
	for i := range slots {
		slot := &slots[i]
		late := 0
		for j := range slot.plan.Items {
			item := &slot.plan.Items[j]
			if item.State != ItemPlanned || item.Deadline == "" {
				continue
			}
			if slot.date > item.Deadline {
				late++
				item.Late = true
			}
		}
		if late > 0 {
			slot.plan.Overload = true
			appendReason(slot.plan, fmt.Sprintf("%d review(s) are scheduled after their deadline", late))
		}
	}
}

func appendReason(plan *DailyPlan, reason string) {
	for _, existing := range plan.OverloadReasons {
		if existing == reason {
			return
		}
	}
	plan.OverloadReasons = append(plan.OverloadReasons, reason)
}

func dayIndex(slots []scheduleDay, date string) int {
	for i := range slots {
		if slots[i].date == date {
			return i
		}
	}
	return -1
}

func sortPlanItems(items []PlanItem) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].State != items[j].State {
			return items[i].State == ItemCompleted
		}
		if items[i].Locked != items[j].Locked {
			return items[i].Locked
		}
		if items[i].Score != items[j].Score {
			return items[i].Score > items[j].Score
		}
		if items[i].DueDate != items[j].DueDate {
			return items[i].DueDate < items[j].DueDate
		}
		return items[i].TaskID < items[j].TaskID
	})
}

func maxDateString(a, b string) string {
	if a > b {
		return a
	}
	return b
}
