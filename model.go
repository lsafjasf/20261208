package planreview

import (
	"fmt"
	"math"
)

// LayerKind identifies what an annotation layer contains. The mock and
// store keep these layers distinct instead of flattening every mark into
// one bitmap.
type LayerKind string

const (
	LayerWalls       LayerKind = "walls"
	LayerRooms       LayerKind = "rooms"
	LayerDimensions  LayerKind = "dimensions"
	LayerBlocks      LayerKind = "blocks"
	LayerRecognition LayerKind = "recognition"
	LayerReview      LayerKind = "review"
)

// Layer owns a set of annotations. Bounds use the original image pixel
// coordinate space. An empty Bounds means the layer covers the whole
// drawing.
type Layer struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Kind    LayerKind `json:"kind"`
	Bounds  Rect      `json:"bounds"`
	Z       int       `json:"z"`
	Visible bool      `json:"visible"`
}

// Block is an inserted drawing block. ScaleX/ScaleY only alter the
// block's own geometry; they never establish the drawing's mm-per-pixel
// scale. Revision advances whenever the block moves so dimension
// references can be audited.
type Block struct {
	ID          string  `json:"id"`
	LayerID     string  `json:"layer_id"`
	Label       string  `json:"label"`
	Insert      Point   `json:"insert"`
	WidthPx     float64 `json:"width_px"`
	HeightPx    float64 `json:"height_px"`
	ScaleX      float64 `json:"scale_x"`
	ScaleY      float64 `json:"scale_y"`
	RotationDeg float64 `json:"rotation_deg"`
	Revision    int     `json:"revision"`
}

func scaleFactor(v float64) float64 {
	if v == 0 {
		return 1
	}
	return math.Abs(v)
}

// Bounds computes the block's image-pixel bounds around its insertion
// point. Rotation is applied around the insertion point.
func (b Block) Bounds() Rect {
	w := b.WidthPx * scaleFactor(b.ScaleX)
	h := b.HeightPx * scaleFactor(b.ScaleY)
	if b.RotationDeg == 0 {
		return Rect{X: b.Insert.X - w/2, Y: b.Insert.Y - h/2, W: w, H: h}
	}
	rad := b.RotationDeg * math.Pi / 180
	c, s := math.Cos(rad), math.Sin(rad)
	corners := [][2]float64{
		{-w / 2, -h / 2}, {w / 2, -h / 2}, {w / 2, h / 2}, {-w / 2, h / 2},
	}
	xs := make([]float64, 0, 4)
	ys := make([]float64, 0, 4)
	for _, corner := range corners {
		xs = append(xs, b.Insert.X+corner[0]*c-corner[1]*s)
		ys = append(ys, b.Insert.Y+corner[0]*s+corner[1]*c)
	}
	minX, maxX := xs[0], xs[0]
	minY, maxY := ys[0], ys[0]
	for i := 1; i < 4; i++ {
		minX = math.Min(minX, xs[i])
		maxX = math.Max(maxX, xs[i])
		minY = math.Min(minY, ys[i])
		maxY = math.Max(maxY, ys[i])
	}
	return Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}
}

// Ruler is a physical reference already present in the drawing, such as
// a title-block dimension. Only a ruler like this can back a scale.
type Ruler struct {
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	LayerID string  `json:"layer_id"`
	Pixels  float64 `json:"pixels"`
	KnownMM float64 `json:"known_mm"`
}

// DimensionRef is a dimension annotation tied to one block revision.
// Moving that block leaves the ref in place but invalidates it.
type DimensionRef struct {
	ID            string  `json:"id"`
	BlockID       string  `json:"block_id"`
	BlockRevision int     `json:"block_revision"`
	ValueMM       float64 `json:"value_mm"`
	Region        Rect    `json:"region"`
	Valid         bool    `json:"valid"`
	StaleReason   string  `json:"stale_reason,omitempty"`
}

// Room stores a boundary as recognized on an annotation layer. Pixels
// are always available; converting to millimetres additionally requires
// a confirmed ruler-backed scale.
type Room struct {
	ID            string  `json:"id"`
	LayerID       string  `json:"layer_id"`
	Name          string  `json:"name"`
	Boundary      []Point `json:"boundary"`
	RecognitionID string  `json:"recognition_id"`
}

// Issue is a pending-review problem. Region is in original-image pixels
// so the reviewer can be sent back to the exact source location.
type Issue struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Priority string `json:"priority"`
	LayerID  string `json:"layer_id"`
	BlockID  string `json:"block_id,omitempty"`
	RoomID   string `json:"room_id,omitempty"`
	Region   Rect   `json:"region"`
}

// Drawing is the annotation document. All annotation coordinates use
// the original image's pixel space.
type Drawing struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	ImagePath  string         `json:"image_path"`
	Width      int            `json:"width"`
	Height     int            `json:"height"`
	Layers     []Layer        `json:"layers"`
	Blocks     []Block        `json:"blocks"`
	Rulers     []Ruler        `json:"rulers"`
	Dimensions []DimensionRef `json:"dimensions"`
	Rooms      []Room         `json:"rooms"`
}

func (d Drawing) LayerByID(id string) (Layer, bool) {
	for _, l := range d.Layers {
		if l.ID == id {
			return l, true
		}
	}
	return Layer{}, false
}

func (d Drawing) BlockByID(id string) (Block, bool) {
	for _, b := range d.Blocks {
		if b.ID == id {
			return b, true
		}
	}
	return Block{}, false
}

func (d Drawing) RulerByID(id string) (Ruler, bool) {
	for _, r := range d.Rulers {
		if r.ID == id {
			return r, true
		}
	}
	return Ruler{}, false
}

func (d Drawing) RoomByID(id string) (Room, bool) {
	for _, r := range d.Rooms {
		if r.ID == id {
			return r, true
		}
	}
	return Room{}, false
}

func (d Drawing) layerBounds(l Layer) Rect {
	if l.Bounds.Empty() {
		return Rect{X: 0, Y: 0, W: float64(d.Width), H: float64(d.Height)}
	}
	return l.Bounds
}

// SpatialRelation records the resolved link between a block and the
// layer that owns it. Layout must run before measurements so orphaned
// or out-of-bounds blocks are caught early.
type SpatialRelation struct {
	BlockID         string    `json:"block_id"`
	LayerID         string    `json:"layer_id"`
	LayerKind       LayerKind `json:"layer_kind"`
	BlockBounds     Rect      `json:"block_bounds"`
	LayerBounds     Rect      `json:"layer_bounds"`
	InsertInside    bool      `json:"insert_inside_layer"`
	BoundsIntersect bool      `json:"bounds_intersect_layer"`
	Z               int       `json:"z"`
}

// SpatialReport is the preflight result for layer/block relationships.
type SpatialReport struct {
	DrawingID  string            `json:"drawing_id"`
	Width      int               `json:"width"`
	Height     int               `json:"height"`
	LayerCount int               `json:"layer_count"`
	BlockCount int               `json:"block_count"`
	Relations  []SpatialRelation `json:"relations"`
	Orphans    []string          `json:"orphan_blocks,omitempty"`
	Warnings   []string          `json:"warnings,omitempty"`
}

// EstablishSpatial resolves each block to its owning layer before any
// dimension or room is evaluated. A block without a valid layer is a
// hard error: its spatial meaning cannot be established.
func EstablishSpatial(d Drawing) (SpatialReport, error) {
	report := SpatialReport{
		DrawingID:  d.ID,
		Width:      d.Width,
		Height:     d.Height,
		LayerCount: len(d.Layers),
		BlockCount: len(d.Blocks),
	}
	for _, b := range d.Blocks {
		layer, ok := d.LayerByID(b.LayerID)
		if !ok {
			report.Orphans = append(report.Orphans, b.ID)
			continue
		}
		lb := d.layerBounds(layer)
		bb := b.Bounds()
		rel := SpatialRelation{
			BlockID:         b.ID,
			LayerID:         layer.ID,
			LayerKind:       layer.Kind,
			BlockBounds:     bb,
			LayerBounds:     lb,
			InsertInside:    lb.Contains(b.Insert),
			BoundsIntersect: bb.Intersects(lb),
			Z:               layer.Z,
		}
		if !rel.InsertInside {
			report.Warnings = append(report.Warnings,
				fmt.Sprintf("block %s insertion point lies outside layer %s", b.ID, layer.ID))
		}
		if !rel.BoundsIntersect {
			report.Warnings = append(report.Warnings,
				fmt.Sprintf("block %s bounds do not intersect layer %s", b.ID, layer.ID))
		}
		report.Relations = append(report.Relations, rel)
	}
	if len(report.Orphans) > 0 {
		return report, fmt.Errorf("orphan blocks without a layer: %v", report.Orphans)
	}
	return report, nil
}
