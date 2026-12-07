package planreview

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBlockScaleNeverConfirmsDrawingScale(t *testing.T) {
	store, _ := newMock(t)
	scale := ResolveScale(store.Drawing, store.ScaleBases)
	if scale.Confirmed || scale.MMPerPixel != nil {
		t.Fatalf("block scale must not confirm drawing scale: %+v", scale)
	}
	found := false
	for _, warning := range scale.Warnings {
		if strings.Contains(warning, "block scaling is not a trusted drawing scale") {
			found = true
		}
	}
	if !found {
		t.Fatalf("block scale rejection should be explicit: %v", scale.Warnings)
	}
}

func TestUnconfirmedScaleYieldsRelativeOnlyEvenWithRoomBoundary(t *testing.T) {
	store, _ := newMock(t)
	room, ok := store.Drawing.RoomByID("ROOM-BED")
	if !ok {
		t.Fatal("mock room missing")
	}
	measurement, err := MeasureRoom(store.Drawing, room, store.ScaleBases)
	if err != nil {
		t.Fatal(err)
	}
	if measurement.Mode != "relative" || measurement.Absolute != nil {
		t.Fatalf("unconfirmed scale must stay relative: %+v", measurement)
	}
	if len(measurement.Boundary) != len(room.Boundary) {
		t.Fatal("recognized room boundary must be preserved")
	}
	if measurement.Relative.Bounds.W <= 0 || measurement.Relative.Bounds.H <= 0 {
		t.Fatalf("relative bounds missing: %+v", measurement.Relative)
	}
	data, err := json.Marshal(measurement)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatal(err)
	}
	if _, exists := object["absolute"]; exists {
		t.Fatalf("absolute field leaked into relative measurement: %s", data)
	}
	if strings.Contains(string(data), `"width_mm"`) || strings.Contains(string(data), `"height_mm"`) {
		t.Fatalf("millimetre values leaked into relative measurement: %s", data)
	}
}

func TestConfirmedRulerAllowsAbsoluteDimensions(t *testing.T) {
	store, _ := newMock(t)
	basis, err := NewRulerBasis(store.Drawing, "R-WALL-01", 3000, "reviewer", "title-block ruler",
		time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	store.AddScaleBasis(basis)
	scale := ResolveScale(store.Drawing, store.ScaleBases)
	if !scale.Confirmed || scale.MMPerPixel == nil {
		t.Fatalf("ruler basis should confirm scale: %+v", scale)
	}
	if *scale.MMPerPixel != 5 {
		t.Fatalf("mm per pixel=%v, want 5", *scale.MMPerPixel)
	}
	room, _ := store.Drawing.RoomByID("ROOM-BED")
	measurement, err := MeasureRoom(store.Drawing, room, store.ScaleBases)
	if err != nil {
		t.Fatal(err)
	}
	if measurement.Mode != "absolute" || measurement.Absolute == nil {
		t.Fatalf("confirmed ruler should yield absolute dimensions: %+v", measurement)
	}
	if measurement.Absolute.WidthMM != 3000 || measurement.Absolute.HeightMM != 3000 {
		t.Fatalf("absolute size wrong: %+v", measurement.Absolute)
	}
	if measurement.Absolute.AreaM2 != 9 {
		t.Fatalf("area=%v, want 9", measurement.Absolute.AreaM2)
	}
}

func TestRulerOnBlockLayerCannotSetScale(t *testing.T) {
	drawing := Drawing{
		ID: "D1", Width: 100, Height: 100,
		Layers: []Layer{{ID: "L-BLOCK", Kind: LayerBlocks, Visible: true}},
		Rulers: []Ruler{{ID: "R-BLOCK", LayerID: "L-BLOCK", Pixels: 10, KnownMM: 100}},
	}
	_, err := NewRulerBasis(drawing, "R-BLOCK", 100, "reviewer", "block guess", time.Now())
	if err == nil {
		t.Fatal("a ruler on a block layer must be rejected")
	}
}
