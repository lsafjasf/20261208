package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"defectreview/review"
)

func cmdMock(args []string) error {
	flags := newFlags("mock")
	dir := flags.String("dir", "data", "store directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	summary, err := review.BuildMock(*dir)
	if err != nil {
		return err
	}
	return printJSON(summary)
}

func cmdList(args []string) error {
	flags := newFlags("list")
	dir := flags.String("dir", "data", "store directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	service, err := openService(*dir)
	if err != nil {
		return err
	}
	store, err := service.Snapshot()
	if err != nil {
		return err
	}
	pending := 0
	for _, conflict := range store.Conflicts {
		if conflict.Status == review.ConflictPending {
			pending++
		}
	}
	return printJSON(map[string]any{
		"images":            store.Images,
		"candidates":        store.Candidates,
		"reviews":           store.Reviews,
		"conflicts":         store.Conflicts,
		"pending_conflicts": pending,
		"rules":             store.Rules,
	})
}

func cmdRegister(args []string) error {
	flags := newFlags("register")
	dir := flags.String("dir", "data", "store directory")
	id := flags.String("id", "", "image id")
	version := flags.Int("version", 1, "original image version")
	path := flags.String("path", "", "image file path")
	batch := flags.String("batch", "", "batch id")
	source := flags.String("source", "local", "image source")
	if err := flags.Parse(args); err != nil {
		return err
	}
	service, err := openService(*dir)
	if err != nil {
		return err
	}
	image, err := service.RegisterImage(review.ImageInput{
		ID: *id, Version: *version, Path: *path, BatchID: *batch, Source: *source,
	})
	if err != nil {
		return err
	}
	return printJSON(image)
}

func cmdCandidate(args []string) error {
	flags := newFlags("candidate")
	dir := flags.String("dir", "data", "store directory")
	imageID := flags.String("image", "", "image id")
	version := flags.Int("version", 1, "original image version")
	category := flags.String("category", "", "defect category")
	confidence := flags.Float64("confidence", 0, "model confidence")
	boxValue := flags.String("box", "", "original box x,y,width,height")
	model := flags.String("model", "", "model version")
	source := flags.String("source", "model", "candidate source")
	batch := flags.String("batch", "", "batch id override")
	if err := flags.Parse(args); err != nil {
		return err
	}
	box, err := review.ParseRect(*boxValue)
	if err != nil {
		return err
	}
	service, err := openService(*dir)
	if err != nil {
		return err
	}
	candidate, err := service.AddCandidate(review.CandidateInput{
		ImageID: *imageID, ImageVersion: *version, Category: *category,
		Confidence: *confidence, Box: box, ModelVersion: *model,
		Source: *source, BatchID: *batch,
	})
	if err != nil {
		return err
	}
	return printJSON(candidate)
}

func cmdReview(args []string) error {
	flags := newFlags("review")
	dir := flags.String("dir", "data", "store directory")
	candidateID := flags.String("candidate", "", "candidate id")
	label := flags.String("label", "", "confirmed defect category")
	operator := flags.String("by", "", "review operator")
	source := flags.String("source", "manual-review", "label source")
	disposition := flags.String("disposition", "accept", "defect disposition")
	imageVerdict := flags.String("image-verdict", "", "whole-image verdict")
	boxValue := flags.String("box", "", "original box override x,y,width,height")
	zoomValue := flags.String("zoom", "", "reviewed original region x,y,width,height")
	zoomScale := flags.Int("zoom-scale", 1, "zoom magnification")
	note := flags.String("note", "", "review note")
	if err := flags.Parse(args); err != nil {
		return err
	}
	labelSource, err := review.ParseLabelSource(*source)
	if err != nil {
		return err
	}
	defectDisposition, err := parseDispositionFlag(*disposition)
	if err != nil {
		return err
	}
	wholeImageVerdict, err := parseDispositionFlag(*imageVerdict)
	if err != nil {
		return err
	}
	var box review.Rect
	if strings.TrimSpace(*boxValue) != "" {
		box, err = review.ParseRect(*boxValue)
		if err != nil {
			return err
		}
	}
	var zoom *review.ZoomBinding
	if strings.TrimSpace(*zoomValue) != "" {
		zoomBox, err := review.ParseRect(*zoomValue)
		if err != nil {
			return err
		}
		if *zoomScale < 1 {
			return fmt.Errorf("%w: zoom scale must be positive", review.ErrInvalidInput)
		}
		zoom = &review.ZoomBinding{
			Box: zoomBox, Scale: *zoomScale,
			Width: zoomBox.Width * *zoomScale, Height: zoomBox.Height * *zoomScale,
		}
	}
	service, err := openService(*dir)
	if err != nil {
		return err
	}
	result, err := service.RecordReview(review.ReviewInput{
		CandidateID: *candidateID, Label: *label, DefectDisposition: defectDisposition,
		ImageVerdict: wholeImageVerdict, LabelSource: labelSource, OperatorID: *operator,
		OriginalBox: box, Zoom: zoom, Note: *note,
	})
	if err != nil {
		return err
	}
	return printJSON(result)
}

func cmdAdjudicate(args []string) error {
	flags := newFlags("adjudicate")
	dir := flags.String("dir", "data", "store directory")
	conflictID := flags.String("conflict", "", "conflict id")
	label := flags.String("label", "", "final defect category")
	operator := flags.String("by", "", "adjudicator")
	disposition := flags.String("disposition", "accept", "defect disposition")
	imageVerdict := flags.String("image-verdict", "", "whole-image verdict")
	note := flags.String("note", "", "resolution note")
	if err := flags.Parse(args); err != nil {
		return err
	}
	defectDisposition, err := parseDispositionFlag(*disposition)
	if err != nil {
		return err
	}
	wholeImageVerdict, err := parseDispositionFlag(*imageVerdict)
	if err != nil {
		return err
	}
	service, err := openService(*dir)
	if err != nil {
		return err
	}
	reviewResult, err := service.Adjudicate(review.AdjudicateInput{
		ConflictID: *conflictID, Label: *label, DefectDisposition: defectDisposition,
		ImageVerdict: wholeImageVerdict, OperatorID: *operator, Note: *note,
	})
	if err != nil {
		return err
	}
	return printJSON(reviewResult)
}

func cmdConflicts(args []string) error {
	flags := newFlags("conflicts")
	dir := flags.String("dir", "data", "store directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	service, err := openService(*dir)
	if err != nil {
		return err
	}
	conflicts, err := service.Conflicts()
	if err != nil {
		return err
	}
	pending := 0
	resolved := 0
	for _, conflict := range conflicts {
		if conflict.Status == review.ConflictPending {
			pending++
		}
		if conflict.Status == review.ConflictResolved {
			resolved++
		}
	}
	return printJSON(map[string]any{
		"file":      filepath.Join(*dir, "conflicts.json"),
		"pending":   pending,
		"resolved":  resolved,
		"conflicts": conflicts,
	})
}

func cmdQueue(args []string) error {
	flags := newFlags("queue")
	dir := flags.String("dir", "data", "store directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	service, err := openService(*dir)
	if err != nil {
		return err
	}
	snapshot, err := service.BuildQueue()
	if err != nil {
		return err
	}
	return printJSON(map[string]any{
		"file":  filepath.Join(*dir, "queue.json"),
		"queue": snapshot,
	})
}

func cmdExport(args []string) error {
	flags := newFlags("export")
	dir := flags.String("dir", "data", "store directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	service, err := openService(*dir)
	if err != nil {
		return err
	}
	set, err := service.ExportTraining()
	if err != nil {
		return err
	}
	return printJSON(map[string]any{
		"file":   filepath.Join(*dir, "training-labels.json"),
		"count":  len(set.Labels),
		"labels": set.Labels,
	})
}

func cmdUpgrade(args []string) error {
	flags := newFlags("upgrade")
	dir := flags.String("dir", "data", "store directory")
	model := flags.String("model", "", "new model version")
	if err := flags.Parse(args); err != nil {
		return err
	}
	service, err := openService(*dir)
	if err != nil {
		return err
	}
	report, err := service.UpgradeModel(*model)
	if err != nil {
		return err
	}
	return printJSON(report)
}

func cmdZoom(args []string) error {
	flags := newFlags("zoom")
	dir := flags.String("dir", "data", "store directory")
	imageID := flags.String("image", "", "image id")
	version := flags.Int("version", 0, "image version; 0 means current")
	boxValue := flags.String("box", "", "original box x,y,width,height")
	scale := flags.Int("scale", 4, "zoom scale")
	out := flags.String("out", "", "output PNG path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	box, err := review.ParseRect(*boxValue)
	if err != nil {
		return err
	}
	service, err := openService(*dir)
	if err != nil {
		return err
	}
	store, err := service.Snapshot()
	if err != nil {
		return err
	}
	var imageRecord *review.Image
	if *version > 0 {
		if record, ok := store.ImageVersion(*imageID, *version); ok {
			imageRecord = record
		}
	} else if record, ok := store.CurrentImage(*imageID); ok {
		imageRecord = record
	}
	if imageRecord == nil {
		return fmt.Errorf("%w: image %s v%d", review.ErrNotFound, *imageID, *version)
	}
	sourcePath := imageRecord.Path
	if !filepath.IsAbs(sourcePath) {
		sourcePath = filepath.Join(*dir, sourcePath)
	}
	if strings.TrimSpace(*out) == "" {
		name := fmt.Sprintf("%s-v%d-%d-%d-%d-%d.png", imageRecord.ID,
			imageRecord.Version, box.X, box.Y, box.Width, box.Height)
		*out = filepath.Join(*dir, "zooms", name)
	}
	info, err := review.ZoomRegion(sourcePath, *out, box, *scale)
	if err != nil {
		return err
	}
	return printJSON(info)
}

func cmdDemo(args []string) error {
	flags := newFlags("demo")
	dir := flags.String("dir", "./demo-data", "demo data directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	report, err := review.RunDemo(*dir)
	if err != nil {
		return err
	}
	for _, step := range report.Steps {
		status := "FAIL"
		if step.Pass {
			status = "PASS"
		}
		fmt.Printf("[%s] %s: %s\n", status, step.Name, step.Detail)
	}
	fmt.Printf("\nqueue=%d training_labels=%d rejudged=%d skipped=%d\n",
		len(report.Queue.Items), len(report.Training.Labels),
		report.Upgrade.Rejudged, report.Upgrade.Skipped)
	if !report.Passed {
		return fmt.Errorf("demo invariant failed")
	}
	return nil
}
