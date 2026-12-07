package planreview

import (
	"fmt"
	"time"
)

// Recognition is the immutable output of the recognition model. Reviews
// never mutate it; they are appended to a separate review layer/file.
type Recognition struct {
	ID         string    `json:"id"`
	DrawingID  string    `json:"drawing_id"`
	RoomID     string    `json:"room_id"`
	LayerID    string    `json:"layer_id"`
	Label      string    `json:"label"`
	Region     Rect      `json:"region"`
	Boundary   []Point   `json:"boundary"`
	Confidence float64   `json:"confidence"`
	Model      string    `json:"model"`
	Revision   int       `json:"revision"`
	CapturedAt time.Time `json:"captured_at"`
}

// ReviewEdit records a human adjustment. OriginalRegion and
// OriginalBoundary are filled from the stored recognition by
// RecordReview, not trusted from the caller.
type ReviewEdit struct {
	ID               string    `json:"id"`
	RecognitionID    string    `json:"recognition_id"`
	DrawingID        string    `json:"drawing_id"`
	Action           string    `json:"action"`
	Reviewer         string    `json:"reviewer"`
	At               time.Time `json:"at"`
	Note             string    `json:"note"`
	OriginalRegion   Rect      `json:"original_region"`
	ReviewedRegion   Rect      `json:"reviewed_region"`
	OriginalBoundary []Point   `json:"original_boundary"`
	ReviewedBoundary []Point   `json:"reviewed_boundary,omitempty"`
}

// MergedRecognition is the review view: the original model output stays
// visible and any latest human edit is shown beside it.
type MergedRecognition struct {
	RecognitionID     string      `json:"recognition_id"`
	Label             string      `json:"label"`
	Original          Recognition `json:"original"`
	Review            *ReviewEdit `json:"review,omitempty"`
	EffectiveRegion   Rect        `json:"effective_region"`
	EffectiveBoundary []Point     `json:"effective_boundary"`
	OriginalVisible   bool        `json:"original_visible"`
}

func findRecognition(recs []Recognition, id string) (Recognition, bool) {
	for _, rec := range recs {
		if rec.ID == id {
			return rec, true
		}
	}
	return Recognition{}, false
}

func latestReview(edits []ReviewEdit, recognitionID string) (*ReviewEdit, bool) {
	var latest *ReviewEdit
	for i := range edits {
		edit := &edits[i]
		if edit.RecognitionID != recognitionID {
			continue
		}
		if latest == nil || !edit.At.Before(latest.At) {
			latest = edit
		}
	}
	return latest, latest != nil
}

// MergeRecognition returns the original recognition together with the
// latest review. OriginalVisible is always true: an edit can change the
// effective region, but it cannot hide what the model originally saw.
func MergeRecognition(rec Recognition, edits []ReviewEdit) MergedRecognition {
	view := MergedRecognition{
		RecognitionID:     rec.ID,
		Label:             rec.Label,
		Original:          rec,
		EffectiveRegion:   rec.Region,
		EffectiveBoundary: append([]Point(nil), rec.Boundary...),
		OriginalVisible:   true,
	}
	if edit, ok := latestReview(edits, rec.ID); ok {
		view.Review = edit
		view.EffectiveRegion = edit.ReviewedRegion
		if len(edit.ReviewedBoundary) > 0 {
			view.EffectiveBoundary = append([]Point(nil), edit.ReviewedBoundary...)
		}
	}
	return view
}

// RecordReview appends a human edit without touching the recognition
// store. The canonical original region/boundary is copied from the
// stored model result so a reviewer cannot rewrite history.
func RecordReview(store *Store, edit ReviewEdit) (MergedRecognition, error) {
	rec, ok := findRecognition(store.Recognition, edit.RecognitionID)
	if !ok {
		return MergedRecognition{}, fmt.Errorf("recognition %s not found", edit.RecognitionID)
	}
	switch edit.Action {
	case "adjust_region", "relabel", "confirm":
	default:
		return MergedRecognition{}, fmt.Errorf("unsupported review action %q", edit.Action)
	}
	if edit.ReviewedRegion.Empty() {
		return MergedRecognition{}, fmt.Errorf("reviewed region must not be empty")
	}
	if edit.Reviewer == "" {
		return MergedRecognition{}, fmt.Errorf("reviewer is required")
	}
	if edit.At.IsZero() {
		edit.At = time.Now().UTC()
	}
	if edit.DrawingID == "" {
		edit.DrawingID = rec.DrawingID
	}
	edit.OriginalRegion = rec.Region
	edit.OriginalBoundary = append([]Point(nil), rec.Boundary...)
	store.Reviews = append(store.Reviews, edit)
	return MergeRecognition(rec, store.Reviews), nil
}

func MergeAllRecognitions(recs []Recognition, edits []ReviewEdit) []MergedRecognition {
	out := make([]MergedRecognition, 0, len(recs))
	for _, rec := range recs {
		out = append(out, MergeRecognition(rec, edits))
	}
	return out
}
