package review

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
)

type ZoomInfo struct {
	SourcePath     string `json:"source_path"`
	OutputPath     string `json:"output_path"`
	OriginalBox    Rect   `json:"original_box"`
	Scale          int    `json:"scale"`
	OriginalWidth  int    `json:"original_width"`
	OriginalHeight int    `json:"original_height"`
	ZoomWidth      int    `json:"zoom_width"`
	ZoomHeight     int    `json:"zoom_height"`
	SHA256         string `json:"sha256"`
}

func ZoomRegion(sourcePath, outputPath string, box Rect, scale int) (ZoomInfo, error) {
	if scale < 1 || scale > 32 {
		return ZoomInfo{}, fmt.Errorf("%w: scale must be within [1,32]", ErrZoom)
	}
	handle, err := os.Open(sourcePath)
	if err != nil {
		return ZoomInfo{}, fmt.Errorf("%w: open source: %v", ErrZoom, err)
	}
	decoded, _, err := image.Decode(handle)
	handle.Close()
	if err != nil {
		return ZoomInfo{}, fmt.Errorf("%w: decode source: %v", ErrZoom, err)
	}
	bounds := decoded.Bounds()
	if err := box.Validate(bounds.Dx(), bounds.Dy()); err != nil {
		return ZoomInfo{}, fmt.Errorf("%w: %v", ErrZoom, err)
	}
	crop := image.NewRGBA(image.Rect(0, 0, box.Width, box.Height))
	draw.Draw(crop, crop.Bounds(), decoded,
		image.Pt(box.X+bounds.Min.X, box.Y+bounds.Min.Y), draw.Src)
	scaled := image.NewRGBA(image.Rect(0, 0, box.Width*scale, box.Height*scale))
	for y := 0; y < scaled.Bounds().Dy(); y++ {
		for x := 0; x < scaled.Bounds().Dx(); x++ {
			scaled.SetRGBA(x, y, crop.RGBAAt(x/scale, y/scale))
		}
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return ZoomInfo{}, fmt.Errorf("%w: create output directory: %v", ErrZoom, err)
	}
	temp, err := os.CreateTemp(filepath.Dir(outputPath), ".zoom-*")
	if err != nil {
		return ZoomInfo{}, fmt.Errorf("%w: create output: %v", ErrZoom, err)
	}
	tempPath := temp.Name()
	cleanup := func() {
		temp.Close()
		os.Remove(tempPath)
	}
	if err := png.Encode(temp, scaled); err != nil {
		cleanup()
		return ZoomInfo{}, fmt.Errorf("%w: encode zoom: %v", ErrZoom, err)
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return ZoomInfo{}, fmt.Errorf("%w: sync zoom: %v", ErrZoom, err)
	}
	if err := temp.Close(); err != nil {
		os.Remove(tempPath)
		return ZoomInfo{}, fmt.Errorf("%w: close zoom: %v", ErrZoom, err)
	}
	if err := os.Rename(tempPath, outputPath); err != nil {
		os.Remove(tempPath)
		return ZoomInfo{}, fmt.Errorf("%w: publish zoom: %v", ErrZoom, err)
	}
	digest, err := FileSHA256(outputPath)
	if err != nil {
		return ZoomInfo{}, fmt.Errorf("%w: hash zoom: %v", ErrZoom, err)
	}
	return ZoomInfo{
		SourcePath:     sourcePath,
		OutputPath:     outputPath,
		OriginalBox:    box,
		Scale:          scale,
		OriginalWidth:  bounds.Dx(),
		OriginalHeight: bounds.Dy(),
		ZoomWidth:      scaled.Bounds().Dx(),
		ZoomHeight:     scaled.Bounds().Dy(),
		SHA256:         digest,
	}, nil
}

func MapZoomPoint(box Rect, scale, zoomX, zoomY int) (Point, error) {
	if scale < 1 {
		return Point{}, fmt.Errorf("%w: scale must be positive", ErrZoom)
	}
	if zoomX < 0 || zoomY < 0 || zoomX >= box.Width*scale || zoomY >= box.Height*scale {
		return Point{}, fmt.Errorf("%w: zoom point is outside the scaled region", ErrZoom)
	}
	return Point{X: box.X + zoomX/scale, Y: box.Y + zoomY/scale}, nil
}
