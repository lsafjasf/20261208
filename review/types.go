// Package review implements a versioned image-defect review pipeline using
// only the Go 1.24 standard library.
package review

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

func (r Rect) IsZero() bool {
	return r.X == 0 && r.Y == 0 && r.Width == 0 && r.Height == 0
}

func (r Rect) String() string {
	return fmt.Sprintf("%d,%d,%d,%d", r.X, r.Y, r.Width, r.Height)
}

func (r Rect) Validate(imageWidth, imageHeight int) error {
	if r.Width <= 0 || r.Height <= 0 {
		return fmt.Errorf("%w: box width and height must be positive", ErrInvalidInput)
	}
	if r.X < 0 || r.Y < 0 {
		return fmt.Errorf("%w: box origin must not be negative", ErrInvalidInput)
	}
	if r.X+r.Width > imageWidth || r.Y+r.Height > imageHeight {
		return fmt.Errorf("%w: box %s exceeds original image %dx%d",
			ErrInvalidInput, r.String(), imageWidth, imageHeight)
	}
	return nil
}

func ParseRect(value string) (Rect, error) {
	parts := strings.Split(strings.TrimSpace(value), ",")
	if len(parts) != 4 {
		return Rect{}, fmt.Errorf("%w: box must be x,y,width,height", ErrInvalidInput)
	}
	numbers := make([]int, 4)
	for i, part := range parts {
		number, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return Rect{}, fmt.Errorf("%w: invalid box component %q", ErrInvalidInput, part)
		}
		numbers[i] = number
	}
	return Rect{X: numbers[0], Y: numbers[1], Width: numbers[2], Height: numbers[3]}, nil
}

type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type Disposition string

const (
	DispositionNone   Disposition = ""
	DispositionAccept Disposition = "accept"
	DispositionRework Disposition = "rework"
	DispositionScrap  Disposition = "scrap"
)

func ParseDisposition(value string) (Disposition, error) {
	switch Disposition(strings.ToLower(strings.TrimSpace(value))) {
	case DispositionNone:
		return DispositionNone, nil
	case DispositionAccept:
		return DispositionAccept, nil
	case DispositionRework:
		return DispositionRework, nil
	case DispositionScrap:
		return DispositionScrap, nil
	default:
		return DispositionNone, fmt.Errorf("%w: unknown disposition %q", ErrInvalidInput, value)
	}
}

type LabelStatus string

const (
	LabelConfirmed LabelStatus = "confirmed"
	LabelConflict  LabelStatus = "conflict"
)

type LabelSource string

const (
	SourceManualReview LabelSource = "manual-review"
	SourceAdjudication LabelSource = "adjudication"
	SourceBoundaryMock LabelSource = "boundary-mock"
	SourceImported     LabelSource = "imported"
)

func ParseLabelSource(value string) (LabelSource, error) {
	source := LabelSource(strings.ToLower(strings.TrimSpace(value)))
	switch source {
	case SourceManualReview, SourceAdjudication, SourceBoundaryMock, SourceImported:
		return source, nil
	default:
		return "", fmt.Errorf("%w: unknown label source %q", ErrInvalidInput, value)
	}
}

type Image struct {
	ID            string      `json:"id"`
	Version       int         `json:"version"`
	Path          string      `json:"path"`
	Width         int         `json:"width"`
	Height        int         `json:"height"`
	SHA256        string      `json:"sha256"`
	BatchID       string      `json:"batch_id"`
	Source        string      `json:"source,omitempty"`
	CapturedAt    time.Time   `json:"captured_at"`
	ManualVerdict Disposition `json:"manual_verdict,omitempty"`
	VerdictBy     string      `json:"verdict_by,omitempty"`
	VerdictAt     *time.Time  `json:"verdict_at,omitempty"`
}

func (i Image) VersionTag() string {
	return fmt.Sprintf("v%d", i.Version)
}

type Prediction struct {
	ModelVersion string    `json:"model_version"`
	Category     string    `json:"category"`
	Confidence   float64   `json:"confidence"`
	Box          Rect      `json:"box"`
	At           time.Time `json:"at"`
}

type Candidate struct {
	ID           string       `json:"id"`
	ImageID      string       `json:"image_id"`
	ImageVersion int          `json:"image_version"`
	ImageSHA256  string       `json:"image_sha256"`
	BatchID      string       `json:"batch_id"`
	Category     string       `json:"category"`
	Confidence   float64      `json:"confidence"`
	Box          Rect         `json:"box"`
	ModelVersion string       `json:"model_version"`
	Source       string       `json:"source"`
	CreatedAt    time.Time    `json:"created_at"`
	UpgradedAt   *time.Time   `json:"upgraded_at,omitempty"`
	History      []Prediction `json:"history,omitempty"`
}

type ZoomBinding struct {
	Box    Rect `json:"box"`
	Scale  int  `json:"scale"`
	Width  int  `json:"width"`
	Height int  `json:"height"`
}

type Review struct {
	ID                string       `json:"id"`
	CandidateID       string       `json:"candidate_id"`
	ImageID           string       `json:"image_id"`
	ImageVersion      int          `json:"image_version"`
	ImageSHA256       string       `json:"image_sha256"`
	Label             string       `json:"label"`
	DefectDisposition Disposition  `json:"defect_disposition"`
	ImageVerdict      Disposition  `json:"image_verdict,omitempty"`
	LabelSource       LabelSource  `json:"label_source"`
	OperatorID        string       `json:"operator_id"`
	OriginalBox       Rect         `json:"original_box"`
	Zoom              *ZoomBinding `json:"zoom,omitempty"`
	Note              string       `json:"note,omitempty"`
	Status            LabelStatus  `json:"status"`
	CreatedAt         time.Time    `json:"created_at"`
}

type ConflictStatus string

const (
	ConflictPending  ConflictStatus = "pending_adjudication"
	ConflictResolved ConflictStatus = "resolved"
)

type Conflict struct {
	ID                   string         `json:"id"`
	CandidateID          string         `json:"candidate_id"`
	ImageID              string         `json:"image_id"`
	ImageVersion         int            `json:"image_version"`
	ImageSHA256          string         `json:"image_sha256"`
	OriginalBox          Rect           `json:"original_box"`
	ReviewIDs            []string       `json:"review_ids"`
	ProposedLabels       []string       `json:"proposed_labels"`
	ProposedDispositions []Disposition  `json:"proposed_dispositions"`
	Status               ConflictStatus `json:"status"`
	OpenedAt             time.Time      `json:"opened_at"`
	ResolvedAt           *time.Time     `json:"resolved_at,omitempty"`
	AdjudicationReviewID string         `json:"adjudication_review_id,omitempty"`
	ResolutionNote       string         `json:"resolution_note,omitempty"`
}

type CategoryRule struct {
	Threshold    float64 `json:"threshold"`
	Weight       float64 `json:"weight"`
	AlwaysReview bool    `json:"always_review,omitempty"`
}

type BatchRule struct {
	Threshold   float64 `json:"threshold"`
	Weight      float64 `json:"weight"`
	ForceReview bool    `json:"force_review,omitempty"`
}

type Rules struct {
	DefaultThreshold  float64                 `json:"default_threshold"`
	Categories        map[string]CategoryRule `json:"categories"`
	Batches           map[string]BatchRule    `json:"batches"`
	ManualScrapBoost  float64                 `json:"manual_scrap_boost"`
	ForcedReviewBoost float64                 `json:"forced_review_boost"`
	MaxQueue          int                     `json:"max_queue"`
}

type QueueItem struct {
	Rank          int         `json:"rank"`
	CandidateID   string      `json:"candidate_id"`
	ImageID       string      `json:"image_id"`
	ImageVersion  int         `json:"image_version"`
	BatchID       string      `json:"batch_id"`
	Category      string      `json:"category"`
	Confidence    float64     `json:"confidence"`
	Box           Rect        `json:"original_box"`
	Priority      float64     `json:"priority"`
	Reasons       []string    `json:"reasons"`
	ManualVerdict Disposition `json:"manual_verdict,omitempty"`
	BoundaryMock  bool        `json:"boundary_mock,omitempty"`
}

type QueueSnapshot struct {
	GeneratedAt time.Time   `json:"generated_at"`
	RulesDigest string      `json:"rules_sha256"`
	Items       []QueueItem `json:"items"`
}

type TrainingLabel struct {
	ReviewID          string      `json:"review_id"`
	CandidateID       string      `json:"candidate_id"`
	ImageID           string      `json:"image_id"`
	ImageVersion      int         `json:"image_version"`
	ImageSHA256       string      `json:"image_sha256"`
	OriginalBox       Rect        `json:"original_box"`
	Label             string      `json:"label"`
	DefectDisposition Disposition `json:"defect_disposition"`
	ImageVerdict      Disposition `json:"image_verdict,omitempty"`
	LabelSource       LabelSource `json:"label_source"`
	OperatorID        string      `json:"operator_id"`
	ReviewedAt        time.Time   `json:"reviewed_at"`
}

type TrainingSet struct {
	GeneratedAt time.Time       `json:"generated_at"`
	Labels      []TrainingLabel `json:"labels"`
}

type UpgradeAction struct {
	CandidateID   string  `json:"candidate_id"`
	ImageID       string  `json:"image_id"`
	ImageVersion  int     `json:"image_version"`
	Action        string  `json:"action"`
	Reason        string  `json:"reason"`
	OldCategory   string  `json:"old_category,omitempty"`
	OldConfidence float64 `json:"old_confidence,omitempty"`
	NewCategory   string  `json:"new_category,omitempty"`
	NewConfidence float64 `json:"new_confidence,omitempty"`
}

type UpgradeReport struct {
	ModelVersion string          `json:"model_version"`
	At           time.Time       `json:"at"`
	Actions      []UpgradeAction `json:"actions"`
}

var (
	ErrNotFound          = errors.New("review: record not found")
	ErrInvalidInput      = errors.New("review: invalid input")
	ErrImageVersion      = errors.New("review: image version does not match")
	ErrStaleImageVersion = errors.New("review: image has a newer version")
	ErrConflictPending   = errors.New("review: candidate has a conflict pending adjudication")
	ErrConflictResolved  = errors.New("review: conflict is already resolved")
	ErrConflictNotFound  = errors.New("review: conflict not found")
	ErrRule              = errors.New("review: invalid rule set")
	ErrZoom              = errors.New("review: zoom region failed")
)
