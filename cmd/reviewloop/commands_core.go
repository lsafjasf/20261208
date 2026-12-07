package main

import (
	"fmt"

	"reviewloop/internal/review"
)

func cmdInit(args []string) error {
	fs := newFlagSet("init")
	dir, jsonOut := "", ""
	capacity := fs.Int("capacity", 60, "default daily capacity in minutes")
	addCommonFlags(fs, &dir, &jsonOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	state, err := review.NewService(dir).Init(*capacity)
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(state)
	}
	fmt.Printf("initialized %s (default capacity: %d min)\n", dir, state.DefaultCapacityMinutes)
	return nil
}

func cmdSeed(args []string) error {
	fs := newFlagSet("seed")
	dir, jsonOut := "", ""
	capacity := fs.Int("capacity", 60, "daily capacity in minutes")
	addCommonFlags(fs, &dir, &jsonOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	result, err := review.NewService(dir).SeedDemo(*capacity)
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(result)
	}
	fmt.Printf("demo ready in %s\n", dir)
	fmt.Printf("locked task: %s\n", result.LockedTaskID)
	fmt.Printf("completed/frozen task: %s\n\n", result.CompletedTaskID)
	printSchedule(result.Schedule)
	return nil
}

func cmdAddCourse(args []string) error {
	fs := newFlagSet("add-course")
	dir, jsonOut := "", ""
	id := fs.String("id", "", "optional stable course ID")
	name := fs.String("name", "", "course name")
	addCommonFlags(fs, &dir, &jsonOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := requireFlag("name", *name); err != nil {
		return err
	}
	course, err := review.NewService(dir).CreateCourse(*id, *name)
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(course)
	}
	fmt.Printf("course %s: %s\n", course.ID, course.Name)
	return nil
}

func cmdAddCard(args []string) error {
	fs := newFlagSet("add-card")
	dir, jsonOut := "", ""
	course := fs.String("course", "", "course ID")
	id := fs.String("id", "", "optional stable card ID")
	title := fs.String("title", "", "card title")
	mastery := fs.Float64("mastery", 0.4, "mastery in [0,1]")
	due := fs.String("due", review.Today(), "first due date, YYYY-MM-DD")
	deadline := fs.String("deadline", "", "deadline, defaults to due + 7 days")
	minutes := fs.Int("minutes", 15, "estimated review minutes")
	addCommonFlags(fs, &dir, &jsonOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := requireFlag("course", *course); err != nil {
		return err
	}
	if err := requireFlag("title", *title); err != nil {
		return err
	}
	card, task, err := review.NewService(dir).AddCard(review.AddCardInput{
		ID:              *id,
		CourseID:        *course,
		Title:           *title,
		Mastery:         *mastery,
		DueDate:         *due,
		Deadline:        *deadline,
		EstimateMinutes: *minutes,
	})
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(map[string]any{"card": card, "task": task})
	}
	fmt.Printf("card %s: %s (mastery %.2f)\n", card.ID, card.Title, card.Mastery)
	fmt.Printf("task %s due %s, deadline %s, %d min\n", task.ID, task.DueDate, task.Deadline, task.EstimateMinutes)
	return nil
}

func cmdList(args []string) error {
	fs := newFlagSet("list")
	dir, jsonOut := "", ""
	addCommonFlags(fs, &dir, &jsonOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	state, err := review.NewService(dir).Catalog()
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(state)
	}
	fmt.Printf("courses: %d  cards: %d  tasks: %d  events: %d\n",
		len(state.Courses), len(state.Cards), len(state.Tasks), len(state.Events))
	for _, card := range state.Cards {
		fmt.Printf("\ncard %s  mastery=%.2f  course=%s\n  %s\n",
			card.ID, card.Mastery, card.CourseID, card.Title)
		for _, task := range state.Tasks {
			if task.CardID != card.ID {
				continue
			}
			lock := ""
			if task.Lock != nil {
				lock = fmt.Sprintf(" locked=%s..%s", task.Lock.StartDate, task.Lock.EndDate)
			}
			fmt.Printf("  task %s  %-9s due=%s planned=%s%s\n",
				task.ID, task.Status, task.DueDate, task.PlannedDate, lock)
		}
	}
	return nil
}

func cmdComplete(args []string) error {
	fs := newFlagSet("complete")
	dir, jsonOut := "", ""
	taskID := fs.String("task", "", "pending task ID")
	date := fs.String("date", "", "completion date, defaults to planned date or today")
	minutes := fs.Int("minutes", 0, "actual minutes spent, defaults to estimate")
	change := fs.Float64("mastery-change", 0.05, "mastery change after completion")
	addCommonFlags(fs, &dir, &jsonOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *taskID == "" && fs.NArg() > 0 {
		*taskID = fs.Arg(0)
	}
	if err := requireFlag("task", *taskID); err != nil {
		return err
	}
	completed, next, err := review.NewService(dir).Complete(review.CompleteInput{
		TaskID:         *taskID,
		Date:           *date,
		DurationMinute: *minutes,
		MasteryChange:  *change,
	})
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(map[string]any{"completed": completed, "next": next})
	}
	fmt.Printf("completed %s on %s\n", completed.ID, completed.CompletedDate)
	fmt.Printf("next review %s due %s (deadline %s)\n", next.ID, next.DueDate, next.Deadline)
	return nil
}

func cmdCancel(args []string) error {
	fs := newFlagSet("cancel")
	dir, jsonOut := "", ""
	taskID := fs.String("task", "", "pending task ID")
	reason := fs.String("reason", "", "cancellation reason")
	addCommonFlags(fs, &dir, &jsonOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *taskID == "" && fs.NArg() > 0 {
		*taskID = fs.Arg(0)
	}
	if err := requireFlag("task", *taskID); err != nil {
		return err
	}
	task, err := review.NewService(dir).Cancel(*taskID, *reason)
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(task)
	}
	fmt.Printf("cancelled task %s; prior events and completed reviews were retained\n", task.ID)
	return nil
}

func cmdHistory(args []string) error {
	fs := newFlagSet("history")
	dir, jsonOut := "", ""
	cardID := fs.String("card", "", "optional card ID")
	addCommonFlags(fs, &dir, &jsonOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	events, err := review.NewService(dir).History(*cardID)
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(events)
	}
	fmt.Printf("%d event(s)\n", len(events))
	for _, event := range events {
		fmt.Printf("%s  %-14s card=%s task=%s mastery=%.2f->%.2f %s\n",
			event.Date, event.Kind, event.CardID, event.TaskID,
			event.MasteryBefore, event.MasteryAfter, event.Note)
	}
	return nil
}

func cmdMockMastery(args []string) error {
	fs := newFlagSet("mock-mastery")
	dir, jsonOut := "", ""
	cardID := fs.String("card", "", "card ID")
	delta := fs.Float64("delta", -0.1, "signed mastery drift")
	date := fs.String("date", review.Today(), "date for the mock event")
	note := fs.String("note", "", "optional note")
	addCommonFlags(fs, &dir, &jsonOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := requireFlag("card", *cardID); err != nil {
		return err
	}
	card, err := review.NewService(dir).MockMastery(*cardID, *delta, *date, *note)
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(card)
	}
	fmt.Printf("card %s mastery is now %.3f\n", card.ID, card.Mastery)
	return nil
}

func cmdMockWave(args []string) error {
	fs := newFlagSet("mock-wave")
	dir, jsonOut := "", ""
	cardID := fs.String("card", "", "optional card ID; defaults to all cards")
	start := fs.String("start", review.Today(), "first date for the mock wave")
	days := fs.Int("days", 7, "number of daily drift steps")
	seed := fs.Uint64("seed", 42, "deterministic random seed")
	addCommonFlags(fs, &dir, &jsonOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cards, err := review.NewService(dir).MockWave(*cardID, *start, *days, *seed)
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(cards)
	}
	for _, card := range cards {
		fmt.Printf("card %s mastery after mock wave: %.3f\n", card.ID, card.Mastery)
	}
	return nil
}
