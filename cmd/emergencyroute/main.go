package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"emergencyroute/internal/engine"
	"emergencyroute/internal/filter"
	"emergencyroute/internal/mock"
	"emergencyroute/internal/store"
)

const (
	origin      = "A"
	destination = "B"
	demand      = 120
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	path := "artifacts/plan_versions.json"
	switch os.Args[1] {
	case "run":
		if err := run(path); err != nil {
			fail(err)
		}
	case "show":
		if err := show(path); err != nil {
			fail(err)
		}
	case "confirm":
		fs := flag.NewFlagSet("confirm", flag.ExitOnError)
		planID := fs.String("plan", "", "plan ID to confirm, e.g. A->B:R1")
		operator := fs.String("operator", "duty-officer", "operator name")
		_ = fs.Parse(os.Args[2:])
		if *planID == "" {
			fail(fmt.Errorf("missing -plan"))
		}
		if err := confirm(path, *planID, *operator); err != nil {
			fail(err)
		}
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: emergencyroute [run|show|confirm -plan ID [-operator NAME]]")
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

func criteria(now time.Time) filter.Criteria {
	return filter.Criteria{
		AllowedLocations: []string{"D", "E", "F", "G", "H"},
		Demand:           demand,
		MaxResourceAge:   30 * time.Minute,
		Now:              now,
	}
}

func run(path string) error {
	storage := store.New(path)
	base := mock.BaseTime()
	ticks := []time.Time{
		base,
		base.Add(20 * time.Minute),
		base.Add(30 * time.Minute),
		base.Add(40 * time.Minute),
	}

	// 重新开始演示时清空旧文件，版本流在单次 run 内严格只追加。
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}

	for tick, now := range ticks {
		edges := mock.EdgesAt(now)
		resources := mock.Resources(now)

		// 第一步：持续监测已发出的方案，中断或路线变化先产生失效版本。
		existing, err := storage.Load()
		if err != nil {
			return err
		}
		for _, version := range engine.Monitor(existing, edges, resources, now) {
			if err := storage.Append(version); err != nil {
				return err
			}
			fmt.Printf("[tick %d %s] INVALIDATE %s: %s\n",
				tick, now.Format("15:04"), version.PlanID, version.Reason)
		}

		// 第二步：新推荐只能生成新版本，绝不覆盖旧路线。
		existing, err = storage.Load()
		if err != nil {
			return err
		}
		recommendations, err := engine.Recommend(engine.Recommendation{
			Origin:      origin,
			Destination: destination,
			Demand:      demand,
			Edges:       edges,
			Resources:   resources,
			Criteria:    criteria(now),
			Now:         now,
		}, existing)
		if err != nil {
			return err
		}
		for _, version := range recommendations {
			if err := storage.Append(version); err != nil {
				return err
			}
			tag := "candidate"
			if version.Optimal {
				tag = "OPTIMAL"
			}
			fmt.Printf("[tick %d %s] RECOMMEND v%d %s %s cost=%.2f\n",
				tick, now.Format("15:04"), version.PlanVersion,
				version.PlanID, tag, version.Route.TotalCost)
		}

		// 第三步：tick 2 人工确认当时的最优方案，确认后仍继续被监测。
		if tick == 2 {
			if err := appendConfirm(storage, engine.PlanID(origin, destination, "R1"), "duty-officer", now); err != nil {
				return err
			}
		}
	}

	fmt.Printf("\nversions written to %s\n", path)
	return show(path)
}

func appendConfirm(storage *store.Store, planID, operator string, now time.Time) error {
	existing, err := storage.Load()
	if err != nil {
		return err
	}
	version, err := engine.Confirm(existing, planID, operator, now)
	if err != nil {
		return err
	}
	if err := storage.Append(version); err != nil {
		return err
	}
	fmt.Printf("[%s] CONFIRM v%d %s by %s\n",
		now.Format("15:04"), version.PlanVersion, planID, operator)
	return nil
}

func confirm(path, planID, operator string) error {
	storage := store.New(path)
	existing, err := storage.Load()
	if err != nil {
		return err
	}
	version, err := engine.Confirm(existing, planID, operator, time.Now())
	if err != nil {
		return err
	}
	if err := storage.Append(version); err != nil {
		return err
	}
	fmt.Printf("confirmed %s as v%d\n", planID, version.PlanVersion)
	return nil
}

func show(path string) error {
	storage := store.New(path)
	versions, err := storage.Load()
	if err != nil {
		return err
	}
	if len(versions) == 0 {
		return store.ErrNotFound
	}

	for _, version := range versions {
		fmt.Printf("\n#%d %s v%d [%s/%s] source=%s at=%s\n",
			version.Seq, version.PlanID, version.PlanVersion,
			version.Kind, version.Status, version.Source,
			version.CreatedAt.Format(time.RFC3339))
		if version.Route != nil {
			fmt.Printf("  route: %v cost=%.2f\n", version.Route.EdgeIDs, version.Route.TotalCost)
			for _, step := range version.Route.Steps {
				fmt.Printf("    - %s->%s edge=%s congestion=%s weight=%.2f source=%s\n",
					step.From, step.To, step.EdgeID, step.Congestion, step.Weight, step.Source)
			}
		}
		if version.Reason != "" {
			fmt.Printf("  reason: %s\n", version.Reason)
		}
		for _, verdict := range version.Verdicts {
			mark := "eligible"
			if !verdict.Eligible {
				mark = "rejected"
			}
			fmt.Printf("  filter %s %s:\n", verdict.ResourceID, mark)
			for _, check := range verdict.Checks {
				pass := "PASS"
				if !check.Passed {
					pass = "FAIL"
				}
				fmt.Printf("    [%s] %s: %s (source=%s, updatedAt=%s)\n",
					pass, check.Dimension, check.Detail,
					check.Source, check.UpdatedAt.Format(time.RFC3339))
			}
		}
	}

	states := store.Replay(versions)
	fmt.Println("\ncurrent plan states:")
	for planID, state := range states {
		fmt.Printf("  %s => %s at v%d (optimal=%v)\n",
			planID, state.Status, state.PlanVersion, state.Latest.Optimal)
	}
	return nil
}
