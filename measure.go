package planreview

import "math"

// RelativeRoom keeps every measurement proportional to the image, which
// is safe without a confirmed construction-drawing scale.
type RelativeRoom struct {
	Bounds Rect  `json:"bounds"`
	Center Point `json:"center"`
}

// AbsoluteRoom is only populated when ResolveScale confirmed a trusted
// ruler. The values describe the room boundary's bounding box.
type AbsoluteRoom struct {
	WidthMM  float64 `json:"width_mm"`
	HeightMM float64 `json:"height_mm"`
	AreaM2   float64 `json:"area_m2"`
}

// RoomMeasurement always carries the recognized boundary and a relative
// position. Absolute is nil when the scale is unconfirmed, regardless of
// how confident the room-boundary model was.
type RoomMeasurement struct {
	RoomID        string          `json:"room_id"`
	RoomName      string          `json:"room_name"`
	RecognitionID string          `json:"recognition_id,omitempty"`
	Boundary      []Point         `json:"boundary"`
	BoundsPx      Rect            `json:"bounds_px"`
	Mode          string          `json:"mode"`
	Relative      RelativeRoom    `json:"relative"`
	Absolute      *AbsoluteRoom   `json:"absolute,omitempty"`
	Scale         ScaleResolution `json:"scale"`
	Warnings      []string        `json:"warnings,omitempty"`
}

// MeasureRoom refuses absolute dimensions unless a ruler-backed scale is
// confirmed. A model-recognized room boundary is geometry, not scale
// evidence, so it can never unlock millimetres by itself.
func MeasureRoom(d Drawing, room Room, bases []ScaleBasis) (RoomMeasurement, error) {
	bounds, ok := BoundsOfPoints(room.Boundary)
	if !ok || bounds.Empty() {
		return RoomMeasurement{}, &geomError{msg: "room " + room.ID + " has no usable boundary"}
	}
	scale := ResolveScale(d, bases)
	result := RoomMeasurement{
		RoomID:        room.ID,
		RoomName:      room.Name,
		RecognitionID: room.RecognitionID,
		Boundary:      append([]Point(nil), room.Boundary...),
		BoundsPx:      bounds,
		Mode:          "relative",
		Relative: RelativeRoom{
			Bounds: bounds.Normalize(float64(d.Width), float64(d.Height)),
			Center: Point{
				X: bounds.Center().X / float64(d.Width),
				Y: bounds.Center().Y / float64(d.Height),
			},
		},
		Scale: scale,
	}
	result.Warnings = append(result.Warnings,
		"room boundary is a model recognition result and is not scale evidence")
	if !scale.Confirmed {
		result.Warnings = append(result.Warnings,
			"construction drawing scale unconfirmed; absolute dimensions withheld")
		return result, nil
	}
	mmPerPixel := *scale.MMPerPixel
	widthMM := bounds.W * mmPerPixel
	heightMM := bounds.H * mmPerPixel
	result.Mode = "absolute"
	result.Absolute = &AbsoluteRoom{
		WidthMM:  round2(widthMM),
		HeightMM: round2(heightMM),
		AreaM2:   round2(widthMM * heightMM / 1_000_000),
	}
	return result, nil
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

type geomError struct {
	msg string
}

func (e *geomError) Error() string {
	return e.msg
}
