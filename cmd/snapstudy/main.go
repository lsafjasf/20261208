package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"snapstudy/internal/domain"
	"snapstudy/internal/engine"
	"snapstudy/internal/store"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func dataDir() string {
	if d := os.Getenv("SNAPSTUDY_DIR"); d != "" {
		return d
	}
	return "./data"
}

func openEngine() (*engine.Engine, *store.Store, error) {
	st, err := store.New(dataDir())
	if err != nil {
		return nil, nil, err
	}
	return engine.New(st), st, nil
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return nil
	}
	switch args[0] {
	case "slice-add":
		return sliceAdd(args[1:])
	case "slice-append":
		return sliceAppend(args[1:])
	case "slice-withdraw":
		return sliceWithdraw(args[1:])
	case "slice-revise":
		return sliceRevise(args[1:])
	case "slice-list":
		return sliceList()
	case "snapshot-freeze":
		return snapshotFreeze()
	case "snapshot-verify":
		return snapshotVerify(args[1:])
	case "report-build":
		return reportBuild(args[1:])
	case "report-history":
		return reportHistory()
	case "replay-mock":
		return replayMock()
	case "help":
		usage()
		return nil
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func usage() {
	fmt.Fprintln(os.Stdout, strings.Join([]string{
		"snapstudy: reproducible, snapshot-bound research reports",
		"",
		"  slice-add METRIC START END KIND LOCATOR p=YYYY-MM-DD:v,...",
		"  slice-append SLICE_ID KIND LOCATOR p=YYYY-MM-DD:v,...",
		"  slice-withdraw SLICE_ID REASON",
		"  slice-revise SLICE_ID AUTHOR REASON YYYY-MM-DD NEW_VALUE",
		"  slice-list",
		"  snapshot-freeze",
		"  snapshot-verify SNAPSHOT_ID",
		"  report-build SNAPSHOT_ID [NOTE]",
		"  report-history",
		"  replay-mock",
		"",
		"env: SNAPSTUDY_DIR (default ./data)",
	}, "\n"))
}

func parseWindow(start, end string) (domain.TimeWindow, error) {
	s, err := time.Parse("2006-01-02", start)
	if err != nil {
		return domain.TimeWindow{}, err
	}
	e, err := time.Parse("2006-01-02", end)
	if err != nil {
		return domain.TimeWindow{}, err
	}
	return domain.TimeWindow{Start: s.UTC(), End: e.UTC()}, nil
}

func parsePoints(spec string) ([]domain.Point, error) {
	var out []domain.Point
	for _, item := range strings.Split(spec, ",") {
		item = strings.TrimPrefix(item, "p=")
		kv := strings.SplitN(item, ":", 2)
		if len(kv) != 2 {
			return nil, fmt.Errorf("bad point %q, want DATE:VALUE", item)
		}
		t, err := time.Parse("2006-01-02", kv[0])
		if err != nil {
			return nil, err
		}
		v, err := strconv.ParseFloat(kv[1], 64)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.Point{T: t.UTC(), V: v})
	}
	return out, nil
}

func printJSON(v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}
