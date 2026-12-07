package planreview

import (
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

// ImageInfo describes the decoded original drawing image.
type ImageInfo struct {
	Path   string `json:"path"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// PixelBox is an integer crop rectangle on the original image.
type PixelBox struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// IssueLocation is the source-image location of a pending-review issue.
type IssueLocation struct {
	IssueID  string    `json:"issue_id"`
	Title    string    `json:"title"`
	Status   string    `json:"status"`
	Image    ImageInfo `json:"image"`
	PixelBox PixelBox  `json:"pixel_box"`
	InBounds bool      `json:"in_bounds"`
	Clipped  bool      `json:"clipped"`
	CropPath string    `json:"crop_path,omitempty"`
}

func DecodeOriginal(path string) (image.Image, ImageInfo, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, ImageInfo{}, err
	}
	defer file.Close()
	img, _, err := image.Decode(file)
	if err != nil {
		return nil, ImageInfo{}, fmt.Errorf("decode original image %s: %w", path, err)
	}
	b := img.Bounds()
	return img, ImageInfo{Path: path, Width: b.Dx(), Height: b.Dy()}, nil
}

func pixelBox(region Rect, width, height float64) (PixelBox, bool, bool) {
	clipped := region.ClampTo(width, height)
	inBounds := clipped.W > 0 && clipped.H > 0
	x0 := int(math.Floor(clipped.X))
	y0 := int(math.Floor(clipped.Y))
	x1 := int(math.Ceil(clipped.Right()))
	y1 := int(math.Ceil(clipped.Bottom()))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > int(width) {
		x1 = int(width)
	}
	if y1 > int(height) {
		y1 = int(height)
	}
	clippedFlag := !closeEnough(region.X, clipped.X) ||
		!closeEnough(region.Y, clipped.Y) ||
		!closeEnough(region.W, clipped.W) ||
		!closeEnough(region.H, clipped.H)
	return PixelBox{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}, inBounds, clippedFlag
}

// LocateIssue opens the original raster and maps the issue region back
// to source pixels using only the Go standard library image decoders.
func LocateIssue(d Drawing, issue Issue, imagePath string) (IssueLocation, error) {
	if imagePath == "" {
		imagePath = d.ImagePath
	}
	_, info, err := DecodeOriginal(imagePath)
	if err != nil {
		return IssueLocation{}, err
	}
	box, inBounds, clipped := pixelBox(issue.Region, float64(info.Width), float64(info.Height))
	return IssueLocation{
		IssueID:  issue.ID,
		Title:    issue.Title,
		Status:   issue.Status,
		Image:    info,
		PixelBox: box,
		InBounds: inBounds,
		Clipped:  clipped,
	}, nil
}

// CropIssue writes a PNG crop of the issue's source location. It uses
// image/draw and image/png from the standard library only.
func CropIssue(img image.Image, box PixelBox, outPath string) error {
	if box.Width <= 0 || box.Height <= 0 {
		return fmt.Errorf("cannot crop empty issue region")
	}
	bounds := img.Bounds()
	src := image.Rect(box.X, box.Y, box.X+box.Width, box.Y+box.Height).
		Intersect(bounds)
	if src.Empty() {
		return fmt.Errorf("issue region is outside the original image")
	}
	dst := image.NewNRGBA(image.Rect(0, 0, src.Dx(), src.Dy()))
	draw.Draw(dst, dst.Bounds(), img, src.Min, draw.Src)
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	file, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, dst)
}

// LocateAndCrop is the CLI-facing locate operation: locate, then
// optionally write a review crop from the original image.
func LocateAndCrop(d Drawing, issue Issue, imagePath, outDir string) (IssueLocation, error) {
	img, info, err := DecodeOriginal(imagePath)
	if err != nil {
		return IssueLocation{}, err
	}
	box, inBounds, clipped := pixelBox(issue.Region, float64(info.Width), float64(info.Height))
	loc := IssueLocation{
		IssueID:  issue.ID,
		Title:    issue.Title,
		Status:   issue.Status,
		Image:    info,
		PixelBox: box,
		InBounds: inBounds,
		Clipped:  clipped,
	}
	if outDir != "" {
		outPath := filepath.Join(outDir, issue.ID+".png")
		if err := CropIssue(img, box, outPath); err != nil {
			return IssueLocation{}, err
		}
		loc.CropPath = outPath
	}
	return loc, nil
}
