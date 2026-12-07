package planreview

import (
	"fmt"
	"math"
	"time"
)

// ScaleMethod says where a scale basis came from. Block scaling is
// recorded only so it can be rejected explicitly.
type ScaleMethod string

const (
	ScaleRuler         ScaleMethod = "ruler"
	ScaleDimensionLine ScaleMethod = "dimension_line"
	ScaleBlock         ScaleMethod = "block_scale"
)

// ScaleBasis is an audit record for a proposed drawing scale. It is
// stored in its own JSON file, never inferred from block scaling.
type ScaleBasis struct {
	ID            string      `json:"id"`
	DrawingID     string      `json:"drawing_id"`
	Method        ScaleMethod `json:"method"`
	RulerID       string      `json:"ruler_id"`
	Pixels        float64     `json:"pixels"`
	KnownMM       float64     `json:"known_mm"`
	Confirmed     bool        `json:"confirmed"`
	Confidence    float64     `json:"confidence"`
	Evidence      string      `json:"evidence"`
	EstablishedBy string      `json:"established_by"`
	EstablishedAt time.Time   `json:"established_at"`
}

// ScaleResolution is the only door through which absolute dimensions
// may be produced. MMPerPixel is omitted when no trusted basis exists.
type ScaleResolution struct {
	Confirmed  bool        `json:"confirmed"`
	BasisID    string      `json:"basis_id,omitempty"`
	Method     ScaleMethod `json:"method,omitempty"`
	MMPerPixel *float64    `json:"mm_per_pixel,omitempty"`
	Warnings   []string    `json:"warnings,omitempty"`
}

func closeEnough(a, b float64) bool {
	scale := 1 + math.Max(math.Abs(a), math.Abs(b))
	return math.Abs(a-b) <= 1e-6*scale
}

// ResolveScale validates every basis against a physical ruler present in
// the drawing. Block scale bases are always rejected. A ruler on a block
// layer is also rejected because it only describes a reusable symbol.
func ResolveScale(d Drawing, bases []ScaleBasis) ScaleResolution {
	var result ScaleResolution
	var chosenAt time.Time

	for _, basis := range bases {
		if basis.DrawingID != "" && basis.DrawingID != d.ID {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("scale basis %s belongs to drawing %s; ignored", basis.ID, basis.DrawingID))
			continue
		}
		switch basis.Method {
		case ScaleBlock:
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("scale basis %s ignored: block scaling is not a trusted drawing scale", basis.ID))
			continue
		case ScaleRuler, ScaleDimensionLine:
		default:
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("scale basis %s ignored: unknown method %q", basis.ID, basis.Method))
			continue
		}
		if !basis.Confirmed {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("scale basis %s ignored: not confirmed", basis.ID))
			continue
		}
		ruler, ok := d.RulerByID(basis.RulerID)
		if !ok {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("scale basis %s ignored: ruler %s not found", basis.ID, basis.RulerID))
			continue
		}
		if layer, ok := d.LayerByID(ruler.LayerID); ok && layer.Kind == LayerBlocks {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("scale basis %s ignored: ruler %s sits on a block layer", basis.ID, ruler.ID))
			continue
		}
		if basis.Pixels <= 0 || basis.KnownMM <= 0 || ruler.Pixels <= 0 || ruler.KnownMM <= 0 {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("scale basis %s ignored: ruler pixels and known mm must be positive", basis.ID))
			continue
		}
		if !closeEnough(basis.Pixels, ruler.Pixels) || !closeEnough(basis.KnownMM, ruler.KnownMM) {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("scale basis %s ignored: values do not match ruler %s", basis.ID, ruler.ID))
			continue
		}
		mmPerPixel := ruler.KnownMM / ruler.Pixels
		if !basis.EstablishedAt.IsZero() && basis.EstablishedAt.Before(chosenAt) {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("scale basis %s superseded by a newer confirmed basis", basis.ID))
			continue
		}
		result.Confirmed = true
		result.BasisID = basis.ID
		result.Method = basis.Method
		result.MMPerPixel = &mmPerPixel
		chosenAt = basis.EstablishedAt
	}

	if !result.Confirmed {
		result.Warnings = append(result.Warnings,
			"construction drawing scale is unconfirmed; only relative positions are available")
	}
	return result
}

// NewRulerBasis builds a confirmed basis from an existing ruler. The
// caller cannot smuggle in a block scale because the ruler and its layer
// are checked again by ResolveScale.
func NewRulerBasis(d Drawing, rulerID string, knownMM float64, by, evidence string, at time.Time) (ScaleBasis, error) {
	ruler, ok := d.RulerByID(rulerID)
	if !ok {
		return ScaleBasis{}, fmt.Errorf("ruler %s not found", rulerID)
	}
	if knownMM <= 0 {
		knownMM = ruler.KnownMM
	}
	if knownMM <= 0 || ruler.Pixels <= 0 {
		return ScaleBasis{}, fmt.Errorf("ruler %s has no usable physical reference", rulerID)
	}
	if layer, ok := d.LayerByID(ruler.LayerID); ok && layer.Kind == LayerBlocks {
		return ScaleBasis{}, fmt.Errorf("ruler %s is on a block layer and cannot set drawing scale", rulerID)
	}
	return ScaleBasis{
		ID:            fmt.Sprintf("SB-%s", rulerID),
		DrawingID:     d.ID,
		Method:        ScaleRuler,
		RulerID:       rulerID,
		Pixels:        ruler.Pixels,
		KnownMM:       knownMM,
		Confirmed:     true,
		Confidence:    1,
		Evidence:      evidence,
		EstablishedBy: by,
		EstablishedAt: at,
	}, nil
}
