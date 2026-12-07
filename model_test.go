package planreview

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestMockProvidesDistinctAnnotationLayers(t *testing.T) {
	store, _ := newMock(t)
	layout, err := EstablishSpatial(store.Drawing)
	if err != nil {
		t.Fatal(err)
	}
	if layout.LayerCount != 6 || layout.BlockCount != 3 {
		t.Fatalf("unexpected layout counts: %+v", layout)
	}
	if len(layout.Relations) != 3 {
		t.Fatalf("expected one relation per block, got %d", len(layout.Relations))
	}
	kinds := map[LayerKind]bool{}
	for _, layer := range store.Drawing.Layers {
		kinds[layer.Kind] = true
	}
	for _, kind := range []LayerKind{LayerWalls, LayerRooms, LayerDimensions, LayerBlocks, LayerRecognition, LayerReview} {
		if !kinds[kind] {
			t.Fatalf("mock is missing layer kind %s", kind)
		}
	}
	if len(layout.Warnings) != 0 {
		t.Fatalf("mock spatial preflight should be clean: %v", layout.Warnings)
	}
}

func TestSpatialRelationResolvesBlockToLayer(t *testing.T) {
	store, _ := newMock(t)
	layout, err := EstablishSpatial(store.Drawing)
	if err != nil {
		t.Fatal(err)
	}
	for _, relation := range layout.Relations {
		if relation.BlockID == "B-WINDOW-01" {
			if relation.LayerID != "L-BLOCK" || relation.LayerKind != LayerBlocks {
				t.Fatalf("window block resolved to wrong layer: %+v", relation)
			}
			if !relation.InsertInside || !relation.BoundsIntersect {
				t.Fatalf("window block should be spatially inside its layer: %+v", relation)
			}
			return
		}
	}
	t.Fatal("window block relation not found")
}

func TestMockWritesEachAnnotationLayerAsPNG(t *testing.T) {
	store, dir := newMock(t)
	for _, layer := range store.Drawing.Layers {
		path := filepath.Join(dir, "layers", sanitizeLayerName(layer.ID)+".png")
		_, info, err := DecodeOriginal(path)
		if err != nil {
			t.Fatalf("layer %s image missing: %v", layer.ID, err)
		}
		if info.Width != MockWidth || info.Height != MockHeight {
			t.Fatalf("layer %s image size=%dx%d", layer.ID, info.Width, info.Height)
		}
	}
}

func TestSpatialRefusesOrphanBlock(t *testing.T) {
	drawing := Drawing{
		ID: "D1", Width: 100, Height: 100,
		Layers: []Layer{{ID: "L1", Kind: LayerBlocks, Z: 1, Visible: true}},
		Blocks: []Block{{ID: "B-ORPHAN", LayerID: "L-MISSING", Insert: Point{X: 50, Y: 50}, WidthPx: 10, HeightPx: 10, ScaleX: 1, ScaleY: 1, Revision: 1}},
	}
	report, err := EstablishSpatial(drawing)
	if err == nil {
		t.Fatal("orphan block must fail spatial preflight")
	}
	if len(report.Orphans) != 1 || report.Orphans[0] != "B-ORPHAN" {
		t.Fatalf("orphan block not reported: %+v", report.Orphans)
	}
	if !strings.Contains(err.Error(), "B-ORPHAN") {
		t.Fatalf("error should name the orphan: %v", err)
	}
}
