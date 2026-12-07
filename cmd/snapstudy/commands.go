package main

import (
	"fmt"
	"strconv"
	"time"

	"snapstudy/internal/domain"
	"snapstudy/internal/engine"
)

func sliceAdd(args []string) error {
	if len(args) < 6 {
		return fmt.Errorf("usage: slice-add METRIC START END KIND LOCATOR p=...")
	}
	win, err := parseWindow(args[1], args[2])
	if err != nil {
		return err
	}
	points, err := parsePoints(args[5])
	if err != nil {
		return err
	}
	eng, _, err := openEngine()
	if err != nil {
		return err
	}
	src := domain.Source{Kind: args[3], Locator: args[4], FetchedAt: time.Now().UTC()}
	sl, err := eng.AddSlice(args[0], win, points, src)
	if err != nil {
		return err
	}
	return printJSON(sl)
}

func sliceAppend(args []string) error {
	if len(args) < 4 {
		return fmt.Errorf("usage: slice-append SLICE_ID KIND LOCATOR p=...")
	}
	points, err := parsePoints(args[3])
	if err != nil {
		return err
	}
	eng, _, err := openEngine()
	if err != nil {
		return err
	}
	src := domain.Source{Kind: args[1], Locator: args[2], FetchedAt: time.Now().UTC()}
	sl, err := eng.AppendSlice(args[0], points, src)
	if err != nil {
		return err
	}
	return printJSON(sl)
}

func sliceWithdraw(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: slice-withdraw SLICE_ID REASON")
	}
	eng, _, err := openEngine()
	if err != nil {
		return err
	}
	if err := eng.Withdraw(args[0], args[1]); err != nil {
		return err
	}
	fmt.Println("withdrawn:", args[0])
	return nil
}

func sliceRevise(args []string) error {
	if len(args) < 5 {
		return fmt.Errorf("usage: slice-revise SLICE_ID AUTHOR REASON DATE NEW_VALUE")
	}
	t, err := time.Parse("2006-01-02", args[3])
	if err != nil {
		return err
	}
	v, err := strconv.ParseFloat(args[4], 64)
	if err != nil {
		return err
	}
	eng, _, err := openEngine()
	if err != nil {
		return err
	}
	rev, err := eng.Revise(args[0], args[1], args[2], t, v)
	if err != nil {
		return err
	}
	return printJSON(rev)
}

func sliceList() error {
	_, st, err := openEngine()
	if err != nil {
		return err
	}
	slices, err := st.ListSlices()
	if err != nil {
		return err
	}
	return printJSON(slices)
}

func snapshotFreeze() error {
	eng, _, err := openEngine()
	if err != nil {
		return err
	}
	snap, err := eng.FreezeSnapshot()
	if err != nil {
		return err
	}
	return printJSON(snap)
}

func snapshotVerify(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: snapshot-verify SNAPSHOT_ID")
	}
	eng, _, err := openEngine()
	if err != nil {
		return err
	}
	problems, err := eng.VerifySnapshot(args[0])
	if err != nil {
		return err
	}
	return printJSON(map[string]any{"snapshot": args[0], "problems": problems, "ok": len(problems) == 0})
}

func reportBuild(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: report-build SNAPSHOT_ID [NOTE]")
	}
	note := ""
	if len(args) > 1 {
		note = args[1]
	}
	eng, _, err := openEngine()
	if err != nil {
		return err
	}
	report, conflicts, err := eng.BuildReport(args[0], note)
	if err != nil {
		return err
	}
	return printJSON(map[string]any{"report": report, "conflicts": conflicts})
}

func reportHistory() error {
	_, st, err := openEngine()
	if err != nil {
		return err
	}
	type entry struct {
		ReportID string `json:"reportId"`
		Version  int    `json:"version"`
	}
	var out []entry
	for _, id := range st.ReportHistory() {
		r, err := st.LoadReport(id)
		if err != nil {
			return err
		}
		out = append(out, entry{ReportID: id, Version: r.Version})
	}
	return printJSON(out)
}

func replayMock() error {
	sc := engine.MockScenario{
		Name:     "conflict-reversal",
		Metric:   "demo-metric",
		Withdraw: true,
		First: []engine.MockPoint{
			{OffsetDays: 0, Value: 1},
			{OffsetDays: 1, Value: 2},
			{OffsetDays: 2, Value: 3},
		},
		Second: []engine.MockPoint{
			{OffsetDays: 3, Value: 2},
			{OffsetDays: 4, Value: 1},
			{OffsetDays: 5, Value: 0},
		},
	}
	res, err := engine.ReplayMock(sc)
	if err != nil {
		return err
	}
	return printJSON(res)
}
