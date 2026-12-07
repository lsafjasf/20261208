package planreview

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	MockDrawingID = "PLAN-2026-001"
	MockWidth     = 1600
	MockHeight    = 1200
)

// BuildMock writes a local-only fixture: an original raster, one PNG per
// annotation layer, and separate JSON files for drawing, issues,
// recognition, scale bases and human reviews.
func BuildMock(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	layerDir := filepath.Join(dir, "layers")
	if err := os.MkdirAll(layerDir, 0o755); err != nil {
		return nil, err
	}

	d := mockDrawing()
	if err := renderMockLayers(d, layerDir, filepath.Join(dir, "original.png")); err != nil {
		return nil, err
	}
	store := &Store{
		dir:         dir,
		Drawing:     d,
		Issues:      mockIssues(),
		Recognition: mockRecognition(d),
		ScaleBases:  mockScaleBases(),
		Reviews:     mockReviews(d),
	}
	if err := store.Save(); err != nil {
		return nil, err
	}
	return store, nil
}

func mockDrawing() Drawing {
	return Drawing{
		ID:        MockDrawingID,
		Name:      "本地施工图 mock",
		ImagePath: "original.png",
		Width:     MockWidth,
		Height:    MockHeight,
		Layers: []Layer{
			{ID: "L-WALL", Name: "墙体", Kind: LayerWalls, Bounds: Rect{X: 60, Y: 60, W: 1480, H: 1060}, Z: 1, Visible: true},
			{ID: "L-ROOM", Name: "房间填充", Kind: LayerRooms, Bounds: Rect{X: 100, Y: 100, W: 1400, H: 880}, Z: 2, Visible: true},
			{ID: "L-DIM", Name: "尺寸标注", Kind: LayerDimensions, Bounds: Rect{X: 60, Y: 940, W: 1480, H: 200}, Z: 3, Visible: true},
			{ID: "L-BLOCK", Name: "图块", Kind: LayerBlocks, Bounds: Rect{}, Z: 4, Visible: true},
			{ID: "L-AI", Name: "模型识别", Kind: LayerRecognition, Bounds: Rect{}, Z: 5, Visible: true},
			{ID: "L-REVIEW", Name: "人工复核", Kind: LayerReview, Bounds: Rect{}, Z: 6, Visible: true},
		},
		Blocks: []Block{
			{ID: "B-DOOR-01", LayerID: "L-BLOCK", Label: "平开门", Insert: Point{X: 430, Y: 700}, WidthPx: 120, HeightPx: 24, ScaleX: 1, ScaleY: 1, Revision: 1},
			{ID: "B-WINDOW-01", LayerID: "L-BLOCK", Label: "推拉窗", Insert: Point{X: 1200, Y: 210}, WidthPx: 200, HeightPx: 24, ScaleX: 1, ScaleY: 1, Revision: 1},
			{ID: "B-CABINET-01", LayerID: "L-BLOCK", Label: "厨房柜", Insert: Point{X: 1180, Y: 840}, WidthPx: 280, HeightPx: 160, ScaleX: 0.75, ScaleY: 0.75, Revision: 1},
		},
		Rulers: []Ruler{
			{ID: "R-WALL-01", Label: "主卧开间标注", LayerID: "L-DIM", Pixels: 600, KnownMM: 3000},
		},
		Dimensions: []DimensionRef{
			{ID: "DIM-DOOR-01", BlockID: "B-DOOR-01", BlockRevision: 1, ValueMM: 900, Region: Rect{X: 350, Y: 940, W: 260, H: 90}, Valid: true},
			{ID: "DIM-WINDOW-01", BlockID: "B-WINDOW-01", BlockRevision: 1, ValueMM: 1800, Region: Rect{X: 1100, Y: 150, W: 220, H: 110}, Valid: true},
		},
		Rooms: []Room{
			{
				ID: "ROOM-LIVING", LayerID: "L-AI", Name: "客餐厅", RecognitionID: "REC-LIVING",
				Boundary: []Point{{160, 620}, {700, 620}, {700, 940}, {160, 940}},
			},
			{
				ID: "ROOM-BED", LayerID: "L-AI", Name: "主卧", RecognitionID: "REC-BED",
				Boundary: []Point{{760, 180}, {1360, 180}, {1360, 780}, {760, 780}},
			},
		},
	}
}

func mockIssues() []Issue {
	return []Issue{
		{ID: "ISSUE-01", Title: "门洞宽度待核", Status: "pending_review", Priority: "high", LayerID: "L-DIM", BlockID: "B-DOOR-01", Region: Rect{X: 350, Y: 940, W: 260, H: 90}},
		{ID: "ISSUE-02", Title: "窗宽与图块位置不符", Status: "pending_review", Priority: "medium", LayerID: "L-BLOCK", BlockID: "B-WINDOW-01", Region: Rect{X: 1100, Y: 150, W: 220, H: 110}},
		{ID: "ISSUE-03", Title: "主卧识别边界待复核", Status: "pending_review", Priority: "medium", LayerID: "L-AI", RoomID: "ROOM-BED", Region: Rect{X: 740, Y: 160, W: 640, H: 640}},
		{ID: "ISSUE-04", Title: "外墙图层缺线", Status: "resolved", Priority: "low", LayerID: "L-WALL", Region: Rect{X: 60, Y: 60, W: 40, H: 1060}},
	}
}

func mockRecognition(d Drawing) []Recognition {
	captured := time.Date(2026, 12, 8, 1, 30, 0, 0, time.UTC)
	rooms := map[string]Room{}
	for _, room := range d.Rooms {
		rooms[room.ID] = room
	}
	var out []Recognition
	for _, id := range []string{"ROOM-LIVING", "ROOM-BED"} {
		room := rooms[id]
		region, _ := BoundsOfPoints(room.Boundary)
		out = append(out, Recognition{
			ID: "REC-" + id[len("ROOM-"):], DrawingID: d.ID, RoomID: room.ID,
			LayerID: "L-AI", Label: room.Name + "边界", Region: region,
			Boundary: append([]Point(nil), room.Boundary...), Confidence: 0.88,
			Model: "mock-room-seg", Revision: 1, CapturedAt: captured,
		})
	}
	return out
}

func mockScaleBases() []ScaleBasis {
	at := time.Date(2026, 12, 8, 1, 45, 0, 0, time.UTC)
	return []ScaleBasis{{
		ID: "SB-BLOCK-01", DrawingID: MockDrawingID, Method: ScaleBlock,
		RulerID: "B-DOOR-01", Pixels: 120, KnownMM: 900, Confirmed: true,
		Confidence: 0.9, Evidence: "legacy import assumed block scale was drawing scale",
		EstablishedBy: "legacy-import", EstablishedAt: at,
	}}
}

func mockReviews(d Drawing) []ReviewEdit {
	var rec Recognition
	for _, item := range mockRecognition(d) {
		if item.ID == "REC-LIVING" {
			rec = item
		}
	}
	reviewed := rec.Region
	reviewed.X += 10
	reviewed.Y -= 10
	reviewed.W += 10
	reviewed.H += 10
	reviewedBoundary := append([]Point(nil), rec.Boundary...)
	if len(reviewedBoundary) > 0 {
		reviewedBoundary[0].X += 10
		reviewedBoundary[0].Y -= 10
	}
	return []ReviewEdit{{
		ID: "RV-LIVING-01", RecognitionID: rec.ID, DrawingID: rec.DrawingID,
		Action: "adjust_region", Reviewer: "mock-reviewer",
		At:             time.Date(2026, 12, 8, 2, 10, 0, 0, time.UTC),
		Note:           "现场复核：客餐厅边界向东修正 10px，原识别结果保留",
		OriginalRegion: rec.Region, ReviewedRegion: reviewed,
		OriginalBoundary: append([]Point(nil), rec.Boundary...),
		ReviewedBoundary: reviewedBoundary,
	}}
}

func MockSummary() string {
	return fmt.Sprintf("mock drawing %s (%dx%d px) with walls, rooms, dimensions, blocks, recognition and review layers",
		MockDrawingID, MockWidth, MockHeight)
}
