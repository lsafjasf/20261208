package review

import (
	"errors"
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestZoomRegionMapsBackToOriginalCoordinates(t *testing.T) {
	dir := t.TempDir()
	if _, err := BuildMock(dir); err != nil {
		t.Fatalf("BuildMock: %v", err)
	}
	service := newTestService(t, dir)
	store, err := service.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	imageRecord, ok := store.CurrentImage("IMG-EDGE-01")
	if !ok {
		t.Fatalf("missing edge image")
	}
	sourcePath := filepath.Join(dir, imageRecord.Path)
	outputPath := filepath.Join(dir, "zooms", "edge.png")
	box := Rect{0, 232, 8, 8}
	info, err := ZoomRegion(sourcePath, outputPath, box, 8)
	if err != nil {
		t.Fatalf("ZoomRegion: %v", err)
	}
	if info.ZoomWidth != 64 || info.ZoomHeight != 64 ||
		info.OriginalBox != box || info.SHA256 == "" {
		t.Fatalf("zoom info wrong: %+v", info)
	}
	file, err := os.Open(outputPath)
	if err != nil {
		t.Fatalf("open zoom: %v", err)
	}
	config, _, err := image.DecodeConfig(file)
	file.Close()
	if err != nil {
		t.Fatalf("decode zoom: %v", err)
	}
	if config.Width != 64 || config.Height != 64 {
		t.Fatalf("zoom dimensions = %dx%d", config.Width, config.Height)
	}
	point, err := MapZoomPoint(box, 8, 3, 3)
	if err != nil {
		t.Fatalf("MapZoomPoint: %v", err)
	}
	if point != (Point{X: 0, Y: 232}) {
		t.Fatalf("mapped point = %+v", point)
	}
	if _, err := MapZoomPoint(box, 8, 64, 0); !errors.Is(err, ErrZoom) {
		t.Fatalf("out-of-range mapping error = %v", err)
	}
	if _, err := ZoomRegion(sourcePath, outputPath, Rect{1000, 1000, 1, 1}, 2); !errors.Is(err, ErrZoom) {
		t.Fatalf("out-of-image zoom error = %v", err)
	}
	if _, err := ZoomRegion(sourcePath, outputPath, box, 0); !errors.Is(err, ErrZoom) {
		t.Fatalf("invalid scale error = %v", err)
	}
}
