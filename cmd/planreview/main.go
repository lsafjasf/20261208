package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"planreview"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "mock":
		err = cmdMock(os.Args[2:])
	case "layout":
		err = cmdLayout(os.Args[2:])
	case "locate":
		err = cmdLocate(os.Args[2:])
	case "move":
		err = cmdMove(os.Args[2:])
	case "scale":
		err = cmdScale(os.Args[2:])
	case "measure":
		err = cmdMeasure(os.Args[2:])
	case "review":
		err = cmdReview(os.Args[2:])
	case "report":
		err = cmdReport(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  planreview mock    -dir data
  planreview layout  -dir data
  planreview locate  -dir data [-issue ID] [-out crops]
  planreview move    -dir data -block ID -dx N -dy N
  planreview scale   -dir data -ruler ID [-mm N] [-by NAME] [-evidence TEXT]
  planreview measure -dir data [-room ID]
  planreview review  -dir data -recognition ID -x N -y N -w N -h N [-reviewer NAME] [-note TEXT]
  planreview report  -dir data

All coordinates are original-image pixels. Scale must come from a ruler,
never from block scaling. Without a confirmed ruler, measurements stay relative.`)
}

func printJSON(v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

func newFlags(name string) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	return flags
}

func open(dir string) (*planreview.Store, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("-dir is required")
	}
	store, err := planreview.OpenStore(dir)
	if err != nil {
		return nil, err
	}
	if store.Drawing.ID == "" {
		return nil, fmt.Errorf("no drawing.json under %s; run mock first", dir)
	}
	return store, nil
}

func cmdMock(args []string) error {
	flags := newFlags("mock")
	dir := flags.String("dir", "data", "store directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	store, err := planreview.BuildMock(*dir)
	if err != nil {
		return err
	}
	return printJSON(map[string]any{
		"summary":     planreview.MockSummary(),
		"dir":         *dir,
		"original":    store.ImagePath(),
		"layers":      len(store.Drawing.Layers),
		"blocks":      len(store.Drawing.Blocks),
		"issues":      len(store.Issues),
		"recognition": len(store.Recognition),
		"scale_bases": len(store.ScaleBases),
		"reviews":     len(store.Reviews),
	})
}

func cmdLayout(args []string) error {
	flags := newFlags("layout")
	dir := flags.String("dir", "data", "store directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	store, err := open(*dir)
	if err != nil {
		return err
	}
	report, err := planreview.EstablishSpatial(store.Drawing)
	if err != nil {
		return err
	}
	return printJSON(report)
}

func cmdLocate(args []string) error {
	flags := newFlags("locate")
	dir := flags.String("dir", "data", "store directory")
	issueID := flags.String("issue", "", "issue ID; empty means all pending-review issues")
	out := flags.String("out", "", "optional crop output directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	store, err := open(*dir)
	if err != nil {
		return err
	}
	if *issueID != "" {
		issue, ok := store.IssueByID(*issueID)
		if !ok {
			return fmt.Errorf("issue %s not found", *issueID)
		}
		location, err := planreview.LocateAndCrop(store.Drawing, issue, store.ImagePath(), *out)
		if err != nil {
			return err
		}
		return printJSON(location)
	}
	var locations []planreview.IssueLocation
	for _, issue := range store.Issues {
		if issue.Status != "pending_review" {
			continue
		}
		location, err := planreview.LocateAndCrop(store.Drawing, issue, store.ImagePath(), *out)
		if err != nil {
			return err
		}
		locations = append(locations, location)
	}
	return printJSON(locations)
}

func cmdMove(args []string) error {
	flags := newFlags("move")
	dir := flags.String("dir", "data", "store directory")
	blockID := flags.String("block", "", "block ID")
	dx := flags.Float64("dx", 0, "horizontal move in image pixels")
	dy := flags.Float64("dy", 0, "vertical move in image pixels")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *blockID == "" {
		return errors.New("-block is required")
	}
	store, err := open(*dir)
	if err != nil {
		return err
	}
	result, err := planreview.MoveBlock(&store.Drawing, *blockID, *dx, *dy)
	if err != nil {
		return err
	}
	if err := store.Save(); err != nil {
		return err
	}
	return printJSON(result)
}

func cmdScale(args []string) error {
	flags := newFlags("scale")
	dir := flags.String("dir", "data", "store directory")
	rulerID := flags.String("ruler", "", "ruler ID already present in the drawing")
	knownMM := flags.Float64("mm", 0, "known ruler length in mm; defaults to ruler metadata")
	by := flags.String("by", "reviewer", "reviewer name")
	evidence := flags.String("evidence", "title-block ruler", "scale evidence text")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *rulerID == "" {
		return errors.New("-ruler is required")
	}
	store, err := open(*dir)
	if err != nil {
		return err
	}
	basis, err := planreview.NewRulerBasis(store.Drawing, *rulerID, *knownMM, *by, *evidence, time.Now().UTC())
	if err != nil {
		return err
	}
	store.AddScaleBasis(basis)
	if err := store.Save(); err != nil {
		return err
	}
	resolution := planreview.ResolveScale(store.Drawing, store.ScaleBases)
	if !resolution.Confirmed {
		return errors.New("scale basis was recorded but is not trusted")
	}
	return printJSON(map[string]any{"basis": basis, "scale": resolution})
}

func cmdMeasure(args []string) error {
	flags := newFlags("measure")
	dir := flags.String("dir", "data", "store directory")
	roomID := flags.String("room", "", "room ID; empty means all rooms")
	if err := flags.Parse(args); err != nil {
		return err
	}
	store, err := open(*dir)
	if err != nil {
		return err
	}
	var measurements []planreview.RoomMeasurement
	for _, room := range store.Drawing.Rooms {
		if *roomID != "" && room.ID != *roomID {
			continue
		}
		measurement, err := planreview.MeasureRoom(store.Drawing, room, store.ScaleBases)
		if err != nil {
			return err
		}
		measurements = append(measurements, measurement)
	}
	if *roomID != "" && len(measurements) == 0 {
		return fmt.Errorf("room %s not found", *roomID)
	}
	return printJSON(measurements)
}

func cmdReview(args []string) error {
	flags := newFlags("review")
	dir := flags.String("dir", "data", "store directory")
	recognitionID := flags.String("recognition", "", "recognition ID")
	x := flags.Float64("x", 0, "reviewed region x")
	y := flags.Float64("y", 0, "reviewed region y")
	w := flags.Float64("w", 0, "reviewed region width")
	h := flags.Float64("h", 0, "reviewed region height")
	reviewer := flags.String("reviewer", "reviewer", "reviewer name")
	action := flags.String("action", "adjust_region", "adjust_region, relabel or confirm")
	note := flags.String("note", "", "review note")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *recognitionID == "" {
		return errors.New("-recognition is required")
	}
	store, err := open(*dir)
	if err != nil {
		return err
	}
	edit := planreview.ReviewEdit{
		ID:             fmt.Sprintf("RV-%d", len(store.Reviews)+1),
		RecognitionID:  *recognitionID,
		Action:         *action,
		Reviewer:       *reviewer,
		At:             time.Now().UTC(),
		Note:           *note,
		ReviewedRegion: planreview.Rect{X: *x, Y: *y, W: *w, H: *h},
	}
	merged, err := planreview.RecordReview(store, edit)
	if err != nil {
		return err
	}
	if err := store.Save(); err != nil {
		return err
	}
	return printJSON(merged)
}

func cmdReport(args []string) error {
	flags := newFlags("report")
	dir := flags.String("dir", "data", "store directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	store, err := open(*dir)
	if err != nil {
		return err
	}
	report, err := planreview.BuildReport(store)
	if err != nil {
		return err
	}
	return printJSON(report)
}
