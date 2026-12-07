package planreview

import (
	"fmt"
)

// Report is the review-facing aggregate. It starts with spatial
// resolution, then exposes scale status, relative/absolute room
// measurements, dimension health, original+reviewed recognition and
// source-image locations for pending issues.
type Report struct {
	DrawingID     string              `json:"drawing_id"`
	DrawingName   string              `json:"drawing_name"`
	Image         ImageInfo           `json:"image"`
	Spatial       SpatialReport       `json:"spatial"`
	Scale         ScaleResolution     `json:"scale"`
	Rooms         []RoomMeasurement   `json:"rooms"`
	Dimensions    []DimensionAudit    `json:"dimensions"`
	Recognitions  []MergedRecognition `json:"recognitions"`
	PendingIssues []IssueLocation     `json:"pending_issues"`
	Warnings      []string            `json:"warnings,omitempty"`
}

// BuildReport performs layout preflight before any measurement. If a
// block has no owning layer, the report refuses to proceed instead of
// guessing a spatial relationship.
func BuildReport(s *Store) (Report, error) {
	spatial, err := EstablishSpatial(s.Drawing)
	if err != nil {
		return Report{}, err
	}
	_, info, err := DecodeOriginal(s.ImagePath())
	if err != nil {
		return Report{}, err
	}
	report := Report{
		DrawingID:    s.Drawing.ID,
		DrawingName:  s.Drawing.Name,
		Image:        info,
		Spatial:      spatial,
		Scale:        ResolveScale(s.Drawing, s.ScaleBases),
		Recognitions: MergeAllRecognitions(s.Recognition, s.Reviews),
		Warnings:     append([]string(nil), spatial.Warnings...),
	}

	for _, room := range s.Drawing.Rooms {
		measurement, err := MeasureRoom(s.Drawing, room, s.ScaleBases)
		if err != nil {
			report.Warnings = append(report.Warnings, err.Error())
			continue
		}
		report.Rooms = append(report.Rooms, measurement)
		report.Warnings = append(report.Warnings, measurement.Warnings...)
	}
	report.Dimensions = AuditDimensions(s.Drawing)

	for _, issue := range s.Issues {
		if issue.Status != "pending_review" {
			continue
		}
		box, inBounds, clipped := pixelBox(issue.Region, float64(info.Width), float64(info.Height))
		report.PendingIssues = append(report.PendingIssues, IssueLocation{
			IssueID:  issue.ID,
			Title:    issue.Title,
			Status:   issue.Status,
			Image:    info,
			PixelBox: box,
			InBounds: inBounds,
			Clipped:  clipped,
		})
	}
	if !report.Scale.Confirmed {
		report.Warnings = append(report.Warnings,
			"no trusted ruler-backed scale: room results are relative-only")
	}
	for _, audit := range report.Dimensions {
		if !audit.Valid {
			report.Warnings = append(report.Warnings,
				fmt.Sprintf("dimension %s invalid: %s", audit.ID, audit.Reason))
		}
	}
	return report, nil
}
