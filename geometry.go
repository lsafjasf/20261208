package planreview

import "math"

// Point is a location in the original drawing image, measured in pixels
// from the top-left corner. Annotation layers keep this common pixel
// space so layer/block relationships can be resolved before measuring.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Rect is an axis-aligned rectangle in image pixels.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

func (r Rect) Empty() bool {
	return r.W <= 0 || r.H <= 0
}

func (r Rect) Right() float64 {
	return r.X + r.W
}

func (r Rect) Bottom() float64 {
	return r.Y + r.H
}

func (r Rect) Center() Point {
	return Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.X <= r.Right() && p.Y >= r.Y && p.Y <= r.Bottom()
}

func (r Rect) Intersects(other Rect) bool {
	if r.Empty() || other.Empty() {
		return false
	}
	return r.X < other.Right() && other.X < r.Right() &&
		r.Y < other.Bottom() && other.Y < r.Bottom()
}

// ClampTo clips the rectangle to the image bounds. A rectangle that is
// fully outside collapses to a zero-sized rectangle on the nearest edge.
func (r Rect) ClampTo(width, height float64) Rect {
	x0 := math.Max(0, math.Min(width, r.X))
	x1 := math.Max(0, math.Min(width, r.Right()))
	y0 := math.Max(0, math.Min(height, r.Y))
	y1 := math.Max(0, math.Min(height, r.Bottom()))
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// Normalize converts an image-pixel rectangle into fractions of the
// drawing image. Relative coordinates remain meaningful when the
// construction drawing scale is not confirmed.
func (r Rect) Normalize(width, height float64) Rect {
	if width <= 0 || height <= 0 {
		return Rect{}
	}
	return Rect{
		X: r.X / width,
		Y: r.Y / height,
		W: r.W / width,
		H: r.H / height,
	}
}

func BoundsOfPoints(points []Point) (Rect, bool) {
	if len(points) == 0 {
		return Rect{}, false
	}
	minX, maxX := points[0].X, points[0].X
	minY, maxY := points[0].Y, points[0].Y
	for _, p := range points[1:] {
		minX = math.Min(minX, p.X)
		maxX = math.Max(maxX, p.X)
		minY = math.Min(minY, p.Y)
		maxY = math.Max(maxY, p.Y)
	}
	return Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}, true
}
