package review

import (
	"encoding/json"
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestMockBuildsLocalImagesAndBoundaryQueue(t *testing.T) {
	dir := t.TempDir()
	summary, err := BuildMock(dir)
	if err != nil {
		t.Fatalf("BuildMock: %v", err)
	}
	if summary.Images != 4 || summary.Candidates != 8 ||
		summary.BoundaryCandidates != 2 {
		t.Fatalf("mock summary = %+v", summary)
	}
	for _, name := range []string{
		imagesFile, candidatesFile, reviewsFile, conflictsFile, rulesFile,
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
	for _, file := range []string{"weld-01.png", "edge-01.png", "dent-a.png", "dent-b.png"} {
		path := filepath.Join(dir, "mock", file)
		handle, err := os.Open(path)
		if err != nil {
			t.Fatalf("open %s: %v", path, err)
		}
		config, format, err := image.DecodeConfig(handle)
		handle.Close()
		if err != nil || format != "png" || config.Width <= 0 || config.Height <= 0 {
			t.Fatalf("invalid mock image %s: %+v format=%s err=%v",
				path, config, format, err)
		}
	}
	service := newTestService(t, dir)
	snapshot, err := service.BuildQueue()
	if err != nil {
		t.Fatalf("BuildQueue: %v", err)
	}
	boundary := findQueue(t, snapshot, "CD-EDGE-01")
	if !boundary.BoundaryMock || boundary.ImageID != "IMG-EDGE-01" {
		t.Fatalf("boundary candidate not sourced from local mock: %+v", boundary)
	}
	data, err := os.ReadFile(filepath.Join(dir, imagesFile))
	if err != nil {
		t.Fatalf("read images.json: %v", err)
	}
	var images []Image
	if err := json.Unmarshal(data, &images); err != nil {
		t.Fatalf("decode images.json: %v", err)
	}
	if len(images) != 4 {
		t.Fatalf("images.json records = %d", len(images))
	}
	for _, record := range images {
		if record.SHA256 == "" || record.Width <= 0 || record.Height <= 0 {
			t.Fatalf("image record missing hash/dimensions: %+v", record)
		}
	}
}
