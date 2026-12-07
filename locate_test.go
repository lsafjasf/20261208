package planreview

import "testing"

func TestLocatePendingIssueOnOriginalImage(t *testing.T) {
	store, _ := newMock(t)
	_, info, err := DecodeOriginal(store.ImagePath())
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != MockWidth || info.Height != MockHeight {
		t.Fatalf("decoded original size=%dx%d, want %dx%d", info.Width, info.Height,
			MockWidth, MockHeight)
	}
	issue, ok := store.IssueByID("ISSUE-01")
	if !ok {
		t.Fatal("issue missing")
	}
	location, err := LocateIssue(store.Drawing, issue, store.ImagePath())
	if err != nil {
		t.Fatal(err)
	}
	if location.PixelBox != (PixelBox{X: 350, Y: 940, Width: 260, Height: 90}) {
		t.Fatalf("issue pixel box=%+v", location.PixelBox)
	}
	if !location.InBounds || location.Clipped {
		t.Fatalf("issue should be fully in bounds: %+v", location)
	}
	if location.Image.Path != store.ImagePath() {
		t.Fatalf("location should name the original image: %+v", location.Image)
	}
}

func TestLocateAndCropWritesOriginalPixels(t *testing.T) {
	store, _ := newMock(t)
	issue, _ := store.IssueByID("ISSUE-01")
	outDir := t.TempDir()
	location, err := LocateAndCrop(store.Drawing, issue, store.ImagePath(), outDir)
	if err != nil {
		t.Fatal(err)
	}
	if location.CropPath == "" {
		t.Fatal("crop path missing")
	}
	crop, info, err := DecodeOriginal(location.CropPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 260 || info.Height != 90 {
		t.Fatalf("crop size=%dx%d, want 260x90", info.Width, info.Height)
	}
	if bounds := crop.Bounds(); bounds.Dx() != 260 || bounds.Dy() != 90 {
		t.Fatalf("decoded crop bounds=%v", bounds)
	}
}

func TestIssueOutsideImageIsNotPresentedAsLocated(t *testing.T) {
	store, _ := newMock(t)
	outside := Issue{ID: "ISSUE-OUT", Title: "outside", Status: "pending_review",
		Region: Rect{X: 2000, Y: 1500, W: 100, H: 100}}
	location, err := LocateIssue(store.Drawing, outside, store.ImagePath())
	if err != nil {
		t.Fatal(err)
	}
	if location.InBounds || !location.Clipped {
		t.Fatalf("outside issue must be marked clipped/not in bounds: %+v", location)
	}
	if location.PixelBox.Width != 0 || location.PixelBox.Height != 0 {
		t.Fatalf("outside issue should collapse to an empty pixel box: %+v", location.PixelBox)
	}
}
