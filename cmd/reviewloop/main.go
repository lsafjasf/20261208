package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"reviewloop/internal/review"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return nil
	}
	switch args[0] {
	case "init":
		return cmdInit(args[1:])
	case "seed":
		return cmdSeed(args[1:])
	case "add-course":
		return cmdAddCourse(args[1:])
	case "add-card":
		return cmdAddCard(args[1:])
	case "list":
		return cmdList(args[1:])
	case "plan":
		return cmdPlan(args[1:])
	case "show":
		return cmdShow(args[1:])
	case "complete":
		return cmdComplete(args[1:])
	case "cancel":
		return cmdCancel(args[1:])
	case "lock":
		return cmdLock(args[1:])
	case "unlock":
		return cmdUnlock(args[1:])
	case "relax":
		return cmdRelax(args[1:])
	case "capacity":
		return cmdCapacity(args[1:])
	case "mock-mastery":
		return cmdMockMastery(args[1:])
	case "mock-wave":
		return cmdMockWave(args[1:])
	case "history":
		return cmdHistory(args[1:])
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		return fmt.Errorf("unknown command %q; run `reviewloop help`", args[0])
	}
}

func printUsage() {
	fmt.Println(`reviewloop - capacity-aware local review scheduler

Usage:
  reviewloop <command> [flags]

Commands:
  init          Create a fresh data directory
  seed          Build a deterministic demo with locks and a frozen completion
  add-course    Create a course
  add-card      Add a card and its first pending review task
  list          Show courses, cards and tasks
  plan          Rebuild a multi-day capacity-aware schedule
  show          Print one persisted daily plan as JSON
  complete      Complete one task and create its next spaced review
  cancel        Cancel one task without deleting prior events
  lock          Manually pin one review inside a lock window
  unlock        Release a manual lock
  relax         Add extra minutes to one day's capacity with a reason
  capacity      Set one day's base capacity
  mock-mastery  Apply one local mastery drift
  mock-wave     Apply deterministic per-day mastery drift
  history       Show append-only review history

Every command accepts --dir (default: REVIEWLOOP_DATA or "data").
Run "reviewloop <command> -h" for command-specific flags.`)
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}

func defaultDir() string {
	if value := os.Getenv("REVIEWLOOP_DATA"); value != "" {
		return value
	}
	return "data"
}

func addCommonFlags(fs *flag.FlagSet, dir, asJSON *string) {
	fs.StringVar(dir, "dir", defaultDir(), "data directory")
	fs.StringVar(asJSON, "json", "", "set to a non-empty value to print machine-readable JSON")
}

func wantsJSON(value string) bool {
	return value != "" && value != "false" && value != "0"
}

func printJSON(value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

func printSchedule(result *review.ScheduleResult) {
	fmt.Printf("planned %s..%s (%d day(s))\n", result.StartDate,
		review.AddDays(result.StartDate, result.Days-1), result.Days)
	for _, plan := range result.Plans {
		fmt.Printf("\n%s  capacity=%d min  overload=%t\n", plan.Date,
			plan.EffectiveCapacityMinutes, plan.Overload)
		for _, reason := range plan.OverloadReasons {
			fmt.Printf("  reason: %s\n", reason)
		}
		if len(plan.Items) == 0 {
			fmt.Println("  (no reviews)")
			continue
		}
		for _, item := range plan.Items {
			flags := ""
			if item.State == review.ItemCompleted {
				flags += " [completed/frozen]"
			}
			if item.Locked {
				flags += " [locked]"
			}
			if item.Late {
				flags += " [late]"
			}
			fmt.Printf("  %-18s %-20s %2d min  score=%5.1f%s\n",
				item.TaskID, item.Title, item.EstimateMinutes, item.Score, flags)
		}
	}
}

func requireFlag(name, value string) error {
	if value == "" {
		return errors.New("--" + name + " is required")
	}
	return nil
}
