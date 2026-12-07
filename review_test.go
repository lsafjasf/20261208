package planreview

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReviewCannotHideOriginalRecognition(t *testing.T) {
	store, _ := newMock(t)
	original, ok := findRecognition(store.Recognition, "REC-LIVING")
	if !ok {
		t.Fatal("mock recognition missing")
	}
	reviewed := Rect{X: 150, Y: 600, W: 560, H: 340}
	edit := ReviewEdit{
		ID: "RV-REWRITE", RecognitionID: original.ID, Action: "adjust_region",
		Reviewer: "reviewer-2", At: time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC),
		Note: "regional adjustment",
		// Deliberately bogus original values: RecordReview must ignore them.
		OriginalRegion:   Rect{X: 1, Y: 2, W: 3, H: 4},
		OriginalBoundary: []Point{{X: 9, Y: 9}},
		ReviewedRegion:   reviewed,
	}
	merged, err := RecordReview(store, edit)
	if err != nil {
		t.Fatal(err)
	}
	if !merged.OriginalVisible {
		t.Fatal("original recognition must stay visible")
	}
	if merged.Original.Region != original.Region {
		t.Fatalf("original recognition was rewritten: %+v", merged.Original.Region)
	}
	if merged.Review == nil || merged.Review.OriginalRegion != original.Region {
		t.Fatalf("review snapshot must come from stored recognition: %+v", merged.Review)
	}
	if merged.EffectiveRegion != reviewed {
		t.Fatalf("reviewed region should be effective: %+v", merged.EffectiveRegion)
	}
	if len(store.Recognition) != 2 {
		t.Fatalf("review must not add/remove recognition entries: %d", len(store.Recognition))
	}
	stored, _ := findRecognition(store.Recognition, original.ID)
	if stored.Region != original.Region {
		t.Fatal("stored model recognition was mutated")
	}

	data, err := json.Marshal(merged)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatal(err)
	}
	if object["original_visible"] != true {
		t.Fatalf("serialized review must keep original visible: %s", data)
	}
	originalObj, ok := object["original"].(map[string]any)
	if !ok {
		t.Fatalf("serialized review must contain full original recognition: %s", data)
	}
	if _, ok := originalObj["region"]; !ok {
		t.Fatalf("serialized review dropped original region: %s", data)
	}
}

func TestScaleBasisAndReviewsStayInSeparateJSONFiles(t *testing.T) {
	store, dir := newMock(t)
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"scale_basis.json", "reviews.json", "recognition.json", "drawing.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("missing separate audit file %s: %v", name, err)
		}
	}
	recognitionData, err := os.ReadFile(filepath.Join(dir, "recognition.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(recognitionData), `"reviewer"`) {
		t.Fatalf("manual review leaked into recognition.json: %s", recognitionData)
	}
	reviewsData, err := os.ReadFile(filepath.Join(dir, "reviews.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(reviewsData), `"original_region"`) ||
		!strings.Contains(string(reviewsData), `"reviewed_region"`) {
		t.Fatalf("reviews.json must keep original and reviewed regions: %s", reviewsData)
	}
	scaleData, err := os.ReadFile(filepath.Join(dir, "scale_basis.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(scaleData), `"method": "block_scale"`) {
		t.Fatalf("scale basis file should record its evidence method: %s", scaleData)
	}
}

func TestRecordReviewValidatesInput(t *testing.T) {
	store, _ := newMock(t)
	_, err := RecordReview(store, ReviewEdit{
		ID: "RV-BAD", RecognitionID: "REC-LIVING", Action: "delete_recognition",
		Reviewer: "reviewer", ReviewedRegion: Rect{X: 10, Y: 10, W: 10, H: 10},
	})
	if err == nil {
		t.Fatal("unsupported review action must be rejected")
	}
	_, err = RecordReview(store, ReviewEdit{
		ID: "RV-EMPTY", RecognitionID: "REC-LIVING", Action: "adjust_region",
		Reviewer: "reviewer", ReviewedRegion: Rect{},
	})
	if err == nil {
		t.Fatal("empty reviewed region must be rejected")
	}
}
