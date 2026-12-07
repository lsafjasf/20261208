package planreview

import (
	"testing"
	"time"
)

func TestReportStartsWithSpatialAndWithholdsAbsoluteWithoutScale(t *testing.T) {
	store, _ := newMock(t)
	report, err := BuildReport(store)
	if err != nil {
		t.Fatal(err)
	}
	if report.Image.Width != MockWidth || report.Image.Height != MockHeight {
		t.Fatalf("report original image size wrong: %+v", report.Image)
	}
	if len(report.Spatial.Relations) != len(store.Drawing.Blocks) {
		t.Fatalf("report did not resolve layer/block relations first: %+v", report.Spatial)
	}
	if report.Scale.Confirmed {
		t.Fatal("mock starts without a confirmed ruler scale")
	}
	for _, room := range report.Rooms {
		if room.Mode != "relative" || room.Absolute != nil {
			t.Fatalf("room leaked absolute dimensions without scale: %+v", room)
		}
	}
	if len(report.PendingIssues) != 3 {
		t.Fatalf("pending issue locations=%d, want 3", len(report.PendingIssues))
	}
	for _, issue := range report.PendingIssues {
		if !issue.InBounds || issue.PixelBox.Width <= 0 || issue.PixelBox.Height <= 0 {
			t.Fatalf("pending issue not located on original image: %+v", issue)
		}
	}
	if len(report.Recognitions) != 2 {
		t.Fatalf("recognitions=%d, want 2", len(report.Recognitions))
	}
	for _, recognition := range report.Recognitions {
		if !recognition.OriginalVisible {
			t.Fatalf("original recognition hidden: %+v", recognition)
		}
	}
}

func TestReportAllowsAbsoluteOnlyAfterRulerScale(t *testing.T) {
	store, _ := newMock(t)
	basis, err := NewRulerBasis(store.Drawing, "R-WALL-01", 3000, "reviewer", "title-block ruler",
		time.Date(2026, 12, 8, 5, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	store.AddScaleBasis(basis)
	report, err := BuildReport(store)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Scale.Confirmed {
		t.Fatal("ruler-backed report scale should be confirmed")
	}
	for _, room := range report.Rooms {
		if room.Mode != "absolute" || room.Absolute == nil {
			t.Fatalf("confirmed scale should yield absolute room measurement: %+v", room)
		}
	}
}

func TestReportSurfacesStaleDimensionsAfterMove(t *testing.T) {
	store, _ := newMock(t)
	if _, err := MoveBlock(&store.Drawing, "B-WINDOW-01", -30, 0); err != nil {
		t.Fatal(err)
	}
	report, err := BuildReport(store)
	if err != nil {
		t.Fatal(err)
	}
	invalid := 0
	for _, audit := range report.Dimensions {
		if !audit.Valid {
			invalid++
			if audit.Reason == "" {
				t.Fatalf("invalid dimension without reason: %+v", audit)
			}
		}
	}
	if invalid != 1 {
		t.Fatalf("invalid dimensions=%d, want 1", invalid)
	}
}
