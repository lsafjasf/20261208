package review

import (
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

type MockSummary struct {
	Dir                string `json:"dir"`
	Images             int    `json:"images"`
	Candidates         int    `json:"candidates"`
	BoundaryCandidates int    `json:"boundary_candidates"`
	RulesFile          string `json:"rules_file"`
	QueueFile          string `json:"queue_file"`
}

type mockImageSpec struct {
	ID      string
	File    string
	Width   int
	Height  int
	BatchID string
	Source  string
	Style   string
	Boxes   []Rect
}

type mockCandidateSpec struct {
	ID         string
	ImageID    string
	Category   string
	Confidence float64
	Box        Rect
	Source     string
}

func BuildMock(dir string) (MockSummary, error) {
	if strings.TrimSpace(dir) == "" {
		return MockSummary{}, fmt.Errorf("%w: mock directory is required", ErrInvalidInput)
	}
	if err := os.MkdirAll(filepath.Join(dir, "mock"), 0o755); err != nil {
		return MockSummary{}, err
	}
	for _, name := range []string{
		imagesFile, candidatesFile, reviewsFile, conflictsFile, rulesFile,
		queueFile, trainingFile, upgradeFile,
	} {
		_ = os.Remove(filepath.Join(dir, name))
	}
	images := mockImageSpecs()
	for _, spec := range images {
		path := filepath.Join(dir, "mock", spec.File)
		if err := renderMockImage(path, spec); err != nil {
			return MockSummary{}, err
		}
	}
	service, err := NewService(dir)
	if err != nil {
		return MockSummary{}, err
	}
	now := service.now()
	err = service.Update(func(store *Store) error {
		store.Rules = MockRules()
		for _, spec := range images {
			_, err := store.registerImage(dir, ImageInput{
				ID:         spec.ID,
				Version:    1,
				Path:       filepath.Join("mock", spec.File),
				BatchID:    spec.BatchID,
				Source:     spec.Source,
				CapturedAt: now,
			}, now)
			if err != nil {
				return err
			}
		}
		for _, spec := range mockCandidateSpecs() {
			_, err := store.addCandidate(CandidateInput{
				ID:           spec.ID,
				ImageID:      spec.ImageID,
				ImageVersion: 1,
				Category:     spec.Category,
				Confidence:   spec.Confidence,
				Box:          spec.Box,
				ModelVersion: "mock-model-v1",
				Source:       spec.Source,
			}, now)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return MockSummary{}, err
	}
	boundary := 0
	for _, spec := range mockCandidateSpecs() {
		if strings.HasPrefix(spec.Source, "local-mock:boundary") {
			boundary++
		}
	}
	return MockSummary{
		Dir:                dir,
		Images:             len(images),
		Candidates:         len(mockCandidateSpecs()),
		BoundaryCandidates: boundary,
		RulesFile:          filepath.Join(dir, rulesFile),
		QueueFile:          filepath.Join(dir, queueFile),
	}, nil
}

func MockRules() Rules {
	rules := DefaultRules()
	rules.Batches["BATCH-STD"] = BatchRule{Threshold: 0.90, Weight: 0.00}
	rules.Batches["BATCH-URGENT"] = BatchRule{Threshold: 0.95, Weight: 0.60, ForceReview: true}
	rules.ManualScrapBoost = 2.50
	rules.ForcedReviewBoost = 0.75
	return rules
}

func mockImageSpecs() []mockImageSpec {
	return []mockImageSpec{
		{
			ID: "IMG-WELD-01", File: "weld-01.png", Width: 640, Height: 480,
			BatchID: "BATCH-STD", Source: "local-mock:weld", Style: "weld",
			Boxes: []Rect{{80, 90, 160, 24}, {500, 300, 80, 60}},
		},
		{
			ID: "IMG-EDGE-01", File: "edge-01.png", Width: 320, Height: 240,
			BatchID: "BATCH-URGENT", Source: "local-mock:boundary", Style: "edge",
			Boxes: []Rect{{0, 232, 8, 8}, {280, 20, 32, 32}},
		},
		{
			ID: "IMG-DENT-A", File: "dent-a.png", Width: 320, Height: 240,
			BatchID: "BATCH-STD", Source: "local-mock:similar-pair", Style: "dent",
			Boxes: []Rect{{40, 50, 80, 20}, {180, 70, 60, 18}},
		},
		{
			ID: "IMG-DENT-B", File: "dent-b.png", Width: 320, Height: 240,
			BatchID: "BATCH-STD", Source: "local-mock:similar-pair", Style: "dent",
			Boxes: []Rect{{40, 50, 80, 20}, {180, 70, 60, 18}},
		},
	}
}

func mockCandidateSpecs() []mockCandidateSpec {
	return []mockCandidateSpec{
		{ID: "CD-WELD-01", ImageID: "IMG-WELD-01", Category: "scratch", Confidence: 0.42, Box: Rect{80, 90, 160, 24}, Source: "local-mock:weld"},
		{ID: "CD-WELD-02", ImageID: "IMG-WELD-01", Category: "stain", Confidence: 0.93, Box: Rect{500, 300, 80, 60}, Source: "local-mock:weld"},
		{ID: "CD-EDGE-01", ImageID: "IMG-EDGE-01", Category: "burr", Confidence: 0.61, Box: Rect{0, 232, 8, 8}, Source: "local-mock:boundary"},
		{ID: "CD-EDGE-02", ImageID: "IMG-EDGE-01", Category: "contamination", Confidence: 0.94, Box: Rect{280, 20, 32, 32}, Source: "local-mock:boundary"},
		{ID: "CD-DENT-A1", ImageID: "IMG-DENT-A", Category: "dent", Confidence: 0.58, Box: Rect{40, 50, 80, 20}, Source: "local-mock:similar-pair"},
		{ID: "CD-DENT-A2", ImageID: "IMG-DENT-A", Category: "stain", Confidence: 0.66, Box: Rect{180, 70, 60, 18}, Source: "local-mock:similar-pair"},
		{ID: "CD-DENT-B1", ImageID: "IMG-DENT-B", Category: "dent", Confidence: 0.58, Box: Rect{40, 50, 80, 20}, Source: "local-mock:similar-pair"},
		{ID: "CD-DENT-B2", ImageID: "IMG-DENT-B", Category: "stain", Confidence: 0.66, Box: Rect{180, 70, 60, 18}, Source: "local-mock:similar-pair"},
	}
}

func renderMockImage(path string, spec mockImageSpec) error {
	canvas := image.NewRGBA(image.Rect(0, 0, spec.Width, spec.Height))
	background := color.RGBA{R: 46, G: 50, B: 54, A: 255}
	fillAll(canvas, background)
	gridColor := color.RGBA{R: 58, G: 62, B: 66, A: 255}
	for x := 0; x < spec.Width; x += 16 {
		fillRect(canvas, image.Rect(x, 0, x+1, spec.Height), gridColor)
	}
	for y := 0; y < spec.Height; y += 16 {
		fillRect(canvas, image.Rect(0, y, spec.Width, y+1), gridColor)
	}
	defectColors := []color.RGBA{
		{R: 232, G: 180, B: 64, A: 255},
		{R: 210, G: 92, B: 68, A: 255},
	}
	for i, box := range spec.Boxes {
		fillRect(canvas, image.Rect(box.X, box.Y, box.X+box.Width, box.Y+box.Height),
			defectColors[i%len(defectColors)])
	}
	switch spec.Style {
	case "weld":
		fillRect(canvas, image.Rect(0, 220, 640, 228), color.RGBA{R: 92, G: 98, B: 104, A: 255})
	case "edge":
		fillRect(canvas, image.Rect(0, 0, 4, 240), color.RGBA{R: 78, G: 84, B: 90, A: 255})
		fillRect(canvas, image.Rect(316, 0, 320, 240), color.RGBA{R: 78, G: 84, B: 90, A: 255})
	case "dent":
		fillCircle(canvas, 110, 120, 28, color.RGBA{R: 62, G: 66, B: 72, A: 255})
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, canvas)
}

func fillAll(canvas *image.RGBA, value color.RGBA) {
	fillRect(canvas, canvas.Bounds(), value)
}

func fillRect(canvas *image.RGBA, box image.Rectangle, value color.RGBA) {
	box = box.Intersect(canvas.Bounds())
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			canvas.SetRGBA(x, y, value)
		}
	}
}

func fillCircle(canvas *image.RGBA, cx, cy, radius int, value color.RGBA) {
	radiusSquared := radius * radius
	for y := cy - radius; y <= cy+radius; y++ {
		for x := cx - radius; x <= cx+radius; x++ {
			dx := x - cx
			dy := y - cy
			if dx*dx+dy*dy <= radiusSquared {
				canvas.SetRGBA(x, y, value)
			}
		}
	}
}

func mockPrediction(candidate *Candidate, modelVersion string) (string, float64) {
	categories := []string{"scratch", "stain", "dent", "burr", "contamination"}
	sum := sha256.Sum256([]byte(candidate.ID + "|" + modelVersion + "|" +
		candidate.ImageSHA256 + fmt.Sprintf("|%d|%s", candidate.ImageVersion, candidate.Box.String())))
	category := categories[int(sum[0])%len(categories)]
	unit := float64(uint16(sum[1])<<8|uint16(sum[2])) / 65535.0
	confidence := 0.40 + unit*0.55
	return category, float64(int(confidence*1000)) / 1000.0
}
