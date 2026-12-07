package planreview

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var (
	wallColor   = color.NRGBA{R: 55, G: 63, B: 72, A: 255}
	roomColorA  = color.NRGBA{R: 120, G: 180, B: 220, A: 55}
	roomColorB  = color.NRGBA{R: 150, G: 210, B: 160, A: 55}
	dimColor    = color.NRGBA{R: 190, G: 50, B: 45, A: 230}
	blockColor  = color.NRGBA{R: 150, G: 110, B: 70, A: 170}
	recogColor  = color.NRGBA{R: 40, G: 110, B: 230, A: 170}
	reviewColor = color.NRGBA{R: 180, G: 50, B: 170, A: 110}
)

func renderMockLayers(d Drawing, layerDir, originalPath string) error {
	images := map[string]*image.NRGBA{}
	for _, layer := range d.Layers {
		images[layer.ID] = image.NewNRGBA(image.Rect(0, 0, d.Width, d.Height))
	}
	if err := drawWalls(images["L-WALL"], d); err != nil {
		return err
	}
	drawRooms(images["L-ROOM"], d)
	drawDimensions(images["L-DIM"], d)
	drawBlocks(images["L-BLOCK"], d)
	drawRecognition(images["L-AI"], d)
	drawReviewLayer(images["L-REVIEW"], d)

	for _, layer := range d.Layers {
		name := sanitizeLayerName(layer.ID) + ".png"
		if err := savePNG(filepath.Join(layerDir, name), images[layer.ID]); err != nil {
			return err
		}
	}

	base := image.NewRGBA(image.Rect(0, 0, d.Width, d.Height))
	draw.Draw(base, base.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	layers := append([]Layer(nil), d.Layers...)
	sort.SliceStable(layers, func(i, j int) bool { return layers[i].Z < layers[j].Z })
	for _, layer := range layers {
		draw.Draw(base, base.Bounds(), images[layer.ID], image.Point{}, draw.Over)
	}
	return savePNG(originalPath, base)
}

func sanitizeLayerName(id string) string {
	replacer := strings.NewReplacer("/", "_", "\\", "_", "..", "_", " ", "_")
	return replacer.Replace(id)
}

func savePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, img)
}

func fillRect(img draw.Image, r Rect, c color.Color) {
	if r.Empty() {
		return
	}
	x0, y0 := int(math.Floor(r.X)), int(math.Floor(r.Y))
	x1, y1 := int(math.Ceil(r.Right())), int(math.Ceil(r.Bottom()))
	area := image.Rect(x0, y0, x1, y1).Intersect(img.Bounds())
	if area.Empty() {
		return
	}
	draw.Draw(img, area, &image.Uniform{C: c}, image.Point{}, draw.Over)
}

func strokeRect(img draw.Image, r Rect, thickness float64, c color.Color) {
	fillRect(img, Rect{X: r.X, Y: r.Y, W: r.W, H: thickness}, c)
	fillRect(img, Rect{X: r.X, Y: r.Bottom() - thickness, W: r.W, H: thickness}, c)
	fillRect(img, Rect{X: r.X, Y: r.Y, W: thickness, H: r.H}, c)
	fillRect(img, Rect{X: r.Right() - thickness, Y: r.Y, W: thickness, H: r.H}, c)
}

func line(img draw.Image, a, b Point, thickness float64, c color.Color) {
	dx, dy := b.X-a.X, b.Y-a.Y
	steps := int(math.Max(math.Abs(dx), math.Abs(dy)))
	if steps == 0 {
		fillRect(img, Rect{X: a.X - thickness/2, Y: a.Y - thickness/2, W: thickness, H: thickness}, c)
		return
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		p := Point{X: a.X + dx*t, Y: a.Y + dy*t}
		fillRect(img, Rect{X: p.X - thickness/2, Y: p.Y - thickness/2, W: thickness, H: thickness}, c)
	}
}

func drawBoundary(img draw.Image, points []Point, thickness float64, c color.Color) {
	if len(points) < 2 {
		return
	}
	for i := 0; i < len(points); i++ {
		line(img, points[i], points[(i+1)%len(points)], thickness, c)
	}
}

func drawWalls(img *image.NRGBA, d Drawing) error {
	_ = d
	strokeRect(img, Rect{X: 70, Y: 70, W: 1460, H: 1030}, 20, wallColor)
	fillRect(img, Rect{X: 722, Y: 90, W: 16, H: 1000}, wallColor)
	fillRect(img, Rect{X: 738, Y: 592, W: 772, H: 16}, wallColor)
	return nil
}

func drawRooms(img *image.NRGBA, d Drawing) {
	_ = d
	fillRect(img, Rect{X: 160, Y: 620, W: 540, H: 320}, roomColorA)
	fillRect(img, Rect{X: 760, Y: 180, W: 600, H: 600}, roomColorB)
}

func drawDimensions(img *image.NRGBA, d Drawing) {
	_ = d
	line(img, Point{X: 760, Y: 990}, Point{X: 1360, Y: 990}, 3, dimColor)
	line(img, Point{X: 760, Y: 980}, Point{X: 760, Y: 1000}, 3, dimColor)
	line(img, Point{X: 1360, Y: 980}, Point{X: 1360, Y: 1000}, 3, dimColor)
	line(img, Point{X: 370, Y: 1000}, Point{X: 490, Y: 1000}, 3, dimColor)
	line(img, Point{X: 370, Y: 990}, Point{X: 370, Y: 1010}, 3, dimColor)
	line(img, Point{X: 490, Y: 990}, Point{X: 490, Y: 1010}, 3, dimColor)
}

func drawBlocks(img *image.NRGBA, d Drawing) {
	for _, block := range d.Blocks {
		bounds := block.Bounds()
		fillRect(img, bounds, blockColor)
		strokeRect(img, bounds, 2, color.NRGBA{R: 90, G: 55, B: 20, A: 230})
	}
}

func drawRecognition(img *image.NRGBA, d Drawing) {
	for _, room := range d.Rooms {
		drawBoundary(img, room.Boundary, 3, recogColor)
	}
	for _, block := range d.Blocks {
		bounds := block.Bounds()
		strokeRect(img, bounds, 1, recogColor)
	}
}

func drawReviewLayer(img *image.NRGBA, d Drawing) {
	reviews := mockReviews(d)
	for _, review := range reviews {
		fillRect(img, review.ReviewedRegion, reviewColor)
		strokeRect(img, review.ReviewedRegion, 3, color.NRGBA{R: 170, G: 30, B: 150, A: 220})
	}
}
