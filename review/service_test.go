package review

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewBindsOperatorVersionAndOriginalCoordinates(t *testing.T) {
	dir := t.TempDir()
	service := newTestService(t, dir)
	registerTestImage(t, service, dir, "IMG-1", 1, "BATCH-STD", "img-1.png", 320, 240, 40)
	addTestCandidate(t, service, "CD-1", "IMG-1", 1, "scratch", 0.42, Rect{10, 20, 90, 30})

	box := Rect{12, 22, 80, 26}
	result, err := service.RecordReview(ReviewInput{
		CandidateID: "CD-1", Label: "Scratch", DefectDisposition: DispositionRework,
		LabelSource: SourceManualReview, OperatorID: "operator-7",
		OriginalBox: box, Note: "人工确认",
	})
	if err != nil {
		t.Fatalf("RecordReview: %v", err)
	}
	if result.Review.Status != LabelConfirmed {
		t.Fatalf("status = %s", result.Review.Status)
	}
	if result.Review.Label != "scratch" {
		t.Fatalf("label was not canonicalized: %s", result.Review.Label)
	}
	if result.Review.OperatorID != "operator-7" ||
		result.Review.ImageVersion != 1 ||
		result.Review.ImageSHA256 == "" ||
		result.Review.OriginalBox != box ||
		result.Review.LabelSource != SourceManualReview {
		t.Fatalf("review binding missing: %+v", result.Review)
	}

	data, err := os.ReadFile(filepath.Join(dir, reviewsFile))
	if err != nil {
		t.Fatalf("read reviews.json: %v", err)
	}
	var raw []map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("decode reviews.json: %v", err)
	}
	if len(raw) != 1 {
		t.Fatalf("reviews in JSON = %d", len(raw))
	}
	for _, field := range []string{
		"label_source", "operator_id", "image_version", "image_sha256", "original_box",
	} {
		if _, ok := raw[0][field]; !ok {
			t.Fatalf("reviews.json missing bound field %s", field)
		}
	}
	storedBox, ok := raw[0]["original_box"].(map[string]any)
	if !ok || storedBox["x"] != float64(box.X) || storedBox["width"] != float64(box.Width) {
		t.Fatalf("original_box not persisted: %#v", raw[0]["original_box"])
	}

	set, err := service.ExportTraining()
	if err != nil {
		t.Fatalf("ExportTraining: %v", err)
	}
	if len(set.Labels) != 1 {
		t.Fatalf("training labels = %d", len(set.Labels))
	}
	label := set.Labels[0]
	if label.OperatorID != "operator-7" || label.LabelSource != SourceManualReview ||
		label.OriginalBox != box || label.ImageVersion != 1 ||
		label.ImageSHA256 != result.Review.ImageSHA256 {
		t.Fatalf("training label binding missing: %+v", label)
	}
}

func TestStaleVersionCannotBeReviewedOrTrained(t *testing.T) {
	dir := t.TempDir()
	service := newTestService(t, dir)
	registerTestImage(t, service, dir, "IMG-2", 1, "BATCH-STD", "img-2-v1.png", 320, 240, 50)
	addTestCandidate(t, service, "CD-2", "IMG-2", 1, "dent", 0.50, Rect{30, 30, 40, 20})
	if _, err := service.RecordReview(ReviewInput{
		CandidateID: "CD-2", Label: "dent", DefectDisposition: DispositionAccept,
		OperatorID: "op-v1", OriginalBox: Rect{30, 30, 40, 20},
	}); err != nil {
		t.Fatalf("initial review: %v", err)
	}
	if set, _ := service.ExportTraining(); len(set.Labels) != 1 {
		t.Fatalf("expected one current-version label")
	}

	registerTestImage(t, service, dir, "IMG-2", 2, "BATCH-STD", "img-2-v2.png", 320, 240, 90)
	_, err := service.RecordReview(ReviewInput{
		CandidateID: "CD-2", Label: "dent", DefectDisposition: DispositionAccept,
		OperatorID: "op-stale", OriginalBox: Rect{30, 30, 40, 20},
	})
	if !errors.Is(err, ErrStaleImageVersion) {
		t.Fatalf("stale review error = %v", err)
	}
	set, err := service.ExportTraining()
	if err != nil {
		t.Fatalf("ExportTraining: %v", err)
	}
	if len(set.Labels) != 0 {
		t.Fatalf("stale-version labels leaked into training: %+v", set.Labels)
	}
}

func TestConflictIsSeparatedUntilAdjudicated(t *testing.T) {
	dir := t.TempDir()
	service := newTestService(t, dir)
	registerTestImage(t, service, dir, "IMG-3", 1, "BATCH-STD", "img-3.png", 320, 240, 70)
	addTestCandidate(t, service, "CD-3", "IMG-3", 1, "scratch", 0.45, Rect{20, 20, 50, 30})

	first, err := service.RecordReview(ReviewInput{
		CandidateID: "CD-3", Label: "scratch", DefectDisposition: DispositionRework,
		OperatorID: "op-a", OriginalBox: Rect{20, 20, 50, 30},
	})
	if err != nil {
		t.Fatalf("first review: %v", err)
	}
	second, err := service.RecordReview(ReviewInput{
		CandidateID: "CD-3", Label: "stain", DefectDisposition: DispositionAccept,
		OperatorID: "op-b", OriginalBox: Rect{20, 20, 50, 30},
	})
	if err != nil {
		t.Fatalf("second review: %v", err)
	}
	if second.Conflict == nil || second.Conflict.Status != ConflictPending {
		t.Fatalf("expected pending conflict, got %+v", second.Conflict)
	}
	if len(second.Conflict.ReviewIDs) != 2 {
		t.Fatalf("conflict reviews = %v", second.Conflict.ReviewIDs)
	}
	store, err := service.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	for _, review := range store.Reviews {
		if review.ID == first.Review.ID && review.Status != LabelConflict {
			t.Fatalf("prior confirmed review was not moved to conflict: %+v", review)
		}
	}
	if _, err := service.RecordReview(ReviewInput{
		CandidateID: "CD-3", Label: "scratch", OperatorID: "op-c",
		OriginalBox: Rect{20, 20, 50, 30},
	}); !errors.Is(err, ErrConflictPending) {
		t.Fatalf("review during conflict error = %v", err)
	}
	conflicts, err := service.Conflicts()
	if err != nil || len(conflicts) != 1 || conflicts[0].Status != ConflictPending {
		t.Fatalf("conflicts = %+v, err=%v", conflicts, err)
	}
	set, err := service.ExportTraining()
	if err != nil {
		t.Fatalf("ExportTraining: %v", err)
	}
	if len(set.Labels) != 0 {
		t.Fatalf("conflict labels entered training: %+v", set.Labels)
	}
	report, err := service.UpgradeModel("model-v2")
	if err != nil {
		t.Fatalf("UpgradeModel: %v", err)
	}
	for _, action := range report.Actions {
		if action.CandidateID == "CD-3" &&
			(action.Action != "skipped" ||
				!strings.HasPrefix(action.Reason, "conflict pending adjudication")) {
			t.Fatalf("conflict candidate was rejudged: %+v", action)
		}
	}

	adjudicated, err := service.Adjudicate(AdjudicateInput{
		ConflictID: second.Conflict.ID, Label: "scratch", DefectDisposition: DispositionScrap,
		OperatorID: "op-qa", Note: "以拉丝判废",
	})
	if err != nil {
		t.Fatalf("Adjudicate: %v", err)
	}
	if adjudicated.Status != LabelConfirmed ||
		adjudicated.LabelSource != SourceAdjudication ||
		adjudicated.OperatorID != "op-qa" {
		t.Fatalf("adjudication not confirmed with source/operator: %+v", adjudicated)
	}
	set, err = service.ExportTraining()
	if err != nil {
		t.Fatalf("ExportTraining after adjudication: %v", err)
	}
	if len(set.Labels) != 1 || set.Labels[0].ReviewID != adjudicated.ID ||
		set.Labels[0].LabelSource != SourceAdjudication ||
		set.Labels[0].OperatorID != "op-qa" {
		t.Fatalf("adjudicated label not exported correctly: %+v", set.Labels)
	}
	conflicts, err = service.Conflicts()
	if err != nil || len(conflicts) != 1 || conflicts[0].Status != ConflictResolved ||
		conflicts[0].AdjudicationReviewID != adjudicated.ID {
		t.Fatalf("resolved conflict = %+v, err=%v", conflicts, err)
	}
	if _, err := service.Adjudicate(AdjudicateInput{
		ConflictID: second.Conflict.ID, Label: "scratch", OperatorID: "op-qa",
	}); !errors.Is(err, ErrConflictResolved) {
		t.Fatalf("re-adjudication error = %v", err)
	}
}

func TestReviewRejectsInvalidZoomEvidence(t *testing.T) {
	dir := t.TempDir()
	service := newTestService(t, dir)
	registerTestImage(t, service, dir, "IMG-4", 1, "BATCH-STD", "img-4.png", 320, 240, 30)
	addTestCandidate(t, service, "CD-4", "IMG-4", 1, "burr", 0.50, Rect{0, 232, 8, 8})
	_, err := service.RecordReview(ReviewInput{
		CandidateID: "CD-4", Label: "burr", OperatorID: "op",
		OriginalBox: Rect{0, 232, 8, 8},
		Zoom:        &ZoomBinding{Box: Rect{400, 300, 8, 8}, Scale: 8, Width: 64, Height: 64},
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("out-of-image zoom error = %v", err)
	}
	_, err = service.RecordReview(ReviewInput{
		CandidateID: "CD-4", Label: "burr", OperatorID: "op",
		OriginalBox: Rect{0, 232, 8, 8},
		Zoom:        &ZoomBinding{Box: Rect{0, 232, 8, 8}, Scale: 8, Width: 63, Height: 64},
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("mismatched zoom size error = %v", err)
	}
}
