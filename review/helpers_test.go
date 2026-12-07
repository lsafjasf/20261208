package review

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newTestService(t *testing.T, dir string) *Service {
	t.Helper()
	service, err := NewService(dir)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	tick := 0
	service.Now = func() time.Time {
		tick++
		return base.Add(time.Duration(tick) * time.Second)
	}
	return service
}

func writeTestPNG(t *testing.T, path string, width, height int, shade uint8) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetRGBA(x, y, color.RGBA{R: shade, G: 80, B: 100, A: 255})
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	if err := png.Encode(file, canvas); err != nil {
		file.Close()
		t.Fatalf("encode png: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close png: %v", err)
	}
}

func registerTestImage(t *testing.T, service *Service, dir, id string, version int,
	batch string, path string, width, height int, shade uint8) Image {
	t.Helper()
	writeTestPNG(t, filepath.Join(dir, path), width, height, shade)
	imageRecord, err := service.RegisterImage(ImageInput{
		ID: id, Version: version, Path: path, BatchID: batch, Source: "test",
	})
	if err != nil {
		t.Fatalf("RegisterImage: %v", err)
	}
	return imageRecord
}

func addTestCandidate(t *testing.T, service *Service, id, imageID string, version int,
	category string, confidence float64, box Rect) Candidate {
	t.Helper()
	candidate, err := service.AddCandidate(CandidateInput{
		ID: id, ImageID: imageID, ImageVersion: version, Category: category,
		Confidence: confidence, Box: box, ModelVersion: "test-model-v1", Source: "test",
	})
	if err != nil {
		t.Fatalf("AddCandidate: %v", err)
	}
	return candidate
}

func findQueue(t *testing.T, snapshot QueueSnapshot, candidateID string) QueueItem {
	t.Helper()
	item, ok := queueItem(snapshot.Items, candidateID)
	if !ok {
		t.Fatalf("candidate %s not in queue", candidateID)
	}
	return item
}
