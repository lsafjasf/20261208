package main

import (
	"errors"
	"fmt"

	"reviewloop/internal/review"
)

func cmdPlan(args []string) error {
	fs := newFlagSet("plan")
	dir, jsonOut := "", ""
	start := fs.String("start", review.Today(), "first schedule date, YYYY-MM-DD")
	days := fs.Int("days", 7, "number of days to plan")
	addCommonFlags(fs, &dir, &jsonOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	result, err := review.NewService(dir).Plan(*start, *days)
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(result)
	}
	printSchedule(result)
	return nil
}

func cmdShow(args []string) error {
	fs := newFlagSet("show")
	dir, jsonOut := "", ""
	date := fs.String("date", review.Today(), "daily plan date")
	addCommonFlags(fs, &dir, &jsonOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !review.IsDate(*date) {
		return fmt.Errorf("invalid date %q", *date)
	}
	plan, ok, err := review.NewStore(dir).LoadDay(*date)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("no daily plan for %s; run `reviewloop plan --start %s`", *date, *date)
	}
	_ = jsonOut
	return printJSON(plan)
}

func cmdLock(args []string) error {
	fs := newFlagSet("lock")
	dir, jsonOut := "", ""
	taskID := fs.String("task", "", "pending task ID")
	start := ""
	fs.StringVar(&start, "start", "", "first locked date, defaults to planned date or today")
	fs.StringVar(&start, "date", "", "alias for --start")
	end := fs.String("end", "", "last locked date, defaults to start")
	reason := fs.String("reason", "", "manual lock reason")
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
	service := review.NewService(dir)
	task, err := service.Lock(review.LockInput{
		TaskID:    *taskID,
		StartDate: start,
		EndDate:   *end,
		Reason:    *reason,
	})
	if err != nil {
		return err
	}
	planStart := task.PlannedDate
	if planStart < review.Today() {
		planStart = review.Today()
	}
	schedule, err := service.Plan(planStart, 7)
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(map[string]any{"task": task, "schedule": schedule})
	}
	fmt.Printf("locked task %s for %s..%s\n\n", task.ID,
		task.Lock.StartDate, task.Lock.EndDate)
	printSchedule(schedule)
	return nil
}

func cmdUnlock(args []string) error {
	fs := newFlagSet("unlock")
	dir, jsonOut := "", ""
	taskID := fs.String("task", "", "task ID")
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
	service := review.NewService(dir)
	task, err := service.Unlock(*taskID)
	if err != nil {
		return err
	}
	schedule, err := service.Plan(review.Today(), 7)
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(map[string]any{"task": task, "schedule": schedule})
	}
	fmt.Printf("unlocked task %s\n\n", task.ID)
	printSchedule(schedule)
	return nil
}

func cmdRelax(args []string) error {
	fs := newFlagSet("relax")
	dir, jsonOut := "", ""
	date := fs.String("date", review.Today(), "date with overload")
	minutes := fs.Int("minutes", 0, "extra minutes")
	reason := fs.String("reason", "", "why extra capacity is needed")
	addCommonFlags(fs, &dir, &jsonOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := requireFlag("reason", *reason); err != nil {
		return err
	}
	if *minutes <= 0 {
		return errors.New("--minutes must be positive")
	}
	service := review.NewService(dir)
	plan, err := service.RelaxCapacity(*date, *minutes, *reason)
	if err != nil {
		return err
	}
	schedule, err := service.Plan(*date, 7)
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(map[string]any{"day": plan, "schedule": schedule})
	}
	fmt.Printf("added %d min to %s: %s\n\n", *minutes, *date, *reason)
	printSchedule(schedule)
	return nil
}

func cmdCapacity(args []string) error {
	fs := newFlagSet("capacity")
	dir, jsonOut := "", ""
	date := fs.String("date", review.Today(), "daily plan date")
	minutes := fs.Int("minutes", -1, "base capacity minutes")
	addCommonFlags(fs, &dir, &jsonOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *minutes < 0 {
		return errors.New("--minutes is required and cannot be negative")
	}
	service := review.NewService(dir)
	plan, err := service.SetCapacity(*date, *minutes)
	if err != nil {
		return err
	}
	schedule, err := service.Plan(*date, 7)
	if err != nil {
		return err
	}
	if wantsJSON(jsonOut) {
		return printJSON(map[string]any{"day": plan, "schedule": schedule})
	}
	fmt.Printf("set %s base capacity to %d min\n\n", *date, *minutes)
	printSchedule(schedule)
	return nil
}
