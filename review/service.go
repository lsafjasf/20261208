package review

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type ImageInput struct {
	ID         string
	Version    int
	Path       string
	BatchID    string
	Source     string
	CapturedAt time.Time
}

type CandidateInput struct {
	ID           string
	ImageID      string
	ImageVersion int
	Category     string
	Confidence   float64
	Box          Rect
	ModelVersion string
	Source       string
	BatchID      string
}

type ReviewInput struct {
	CandidateID       string
	Label             string
	DefectDisposition Disposition
	ImageVerdict      Disposition
	LabelSource       LabelSource
	OperatorID        string
	OriginalBox       Rect
	Zoom              *ZoomBinding
	Note              string
}

type ReviewResult struct {
	Review   Review    `json:"review"`
	Conflict *Conflict `json:"conflict,omitempty"`
}

type AdjudicateInput struct {
	ConflictID        string
	Label             string
	DefectDisposition Disposition
	ImageVerdict      Disposition
	OperatorID        string
	Note              string
}

func makeID(prefix string, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return prefix + "-" + strings.ToUpper(hex.EncodeToString(sum[:6]))
}

func canonicalLabel(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func (s *Service) RegisterImage(input ImageInput) (Image, error) {
	var result Image
	err := s.Update(func(store *Store) error {
		image, err := store.registerImage(s.Dir, input, s.now())
		if err != nil {
			return err
		}
		result = image
		return nil
	})
	return result, err
}

func (s *Store) registerImage(dir string, input ImageInput, now time.Time) (Image, error) {
	input.ID = strings.TrimSpace(input.ID)
	input.BatchID = strings.TrimSpace(input.BatchID)
	if input.ID == "" || input.Version < 1 {
		return Image{}, fmt.Errorf("%w: image id and positive version are required", ErrInvalidInput)
	}
	if input.BatchID == "" {
		return Image{}, fmt.Errorf("%w: batch id is required", ErrInvalidInput)
	}
	if strings.TrimSpace(input.Path) == "" {
		return Image{}, fmt.Errorf("%w: image path is required", ErrInvalidInput)
	}
	if existing, ok := s.ImageVersion(input.ID, input.Version); ok {
		return Image{}, fmt.Errorf("%w: %s %s already registered at %s",
			ErrImageVersion, input.ID, existing.VersionTag(), existing.Path)
	}
	if current, ok := s.CurrentImage(input.ID); ok && input.Version <= current.Version {
		return Image{}, fmt.Errorf("%w: new version %d must be greater than current %d",
			ErrImageVersion, input.Version, current.Version)
	}
	path := input.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Image{}, fmt.Errorf("%w: read image: %v", ErrInvalidInput, err)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Image{}, fmt.Errorf("%w: decode image: %v", ErrInvalidInput, err)
	}
	sum := sha256.Sum256(data)
	imageRecord := Image{
		ID:         input.ID,
		Version:    input.Version,
		Path:       input.Path,
		Width:      config.Width,
		Height:     config.Height,
		SHA256:     hex.EncodeToString(sum[:]),
		BatchID:    input.BatchID,
		Source:     input.Source,
		CapturedAt: input.CapturedAt.UTC(),
	}
	if imageRecord.CapturedAt.IsZero() {
		imageRecord.CapturedAt = now.UTC()
	}
	s.Images = append(s.Images, imageRecord)
	return imageRecord, nil
}

func (s *Service) AddCandidate(input CandidateInput) (Candidate, error) {
	var result Candidate
	err := s.Update(func(store *Store) error {
		candidate, err := store.addCandidate(input, s.now())
		if err != nil {
			return err
		}
		result = candidate
		return nil
	})
	return result, err
}

func (s *Store) addCandidate(input CandidateInput, now time.Time) (Candidate, error) {
	input.ImageID = strings.TrimSpace(input.ImageID)
	input.Category = canonicalLabel(input.Category)
	if input.ImageID == "" || input.Category == "" {
		return Candidate{}, fmt.Errorf("%w: image id and category are required", ErrInvalidInput)
	}
	if math.IsNaN(input.Confidence) || math.IsInf(input.Confidence, 0) ||
		input.Confidence < 0 || input.Confidence > 1 {
		return Candidate{}, fmt.Errorf("%w: confidence must be within [0,1]", ErrInvalidInput)
	}
	imageRecord, ok := s.ImageVersion(input.ImageID, input.ImageVersion)
	if !ok {
		return Candidate{}, fmt.Errorf("%w: image %s v%d is not registered",
			ErrImageVersion, input.ImageID, input.ImageVersion)
	}
	current, ok := s.CurrentImage(input.ImageID)
	if !ok || current.Version != imageRecord.Version {
		return Candidate{}, fmt.Errorf("%w: image %s v%d is stale, current version is v%d",
			ErrStaleImageVersion, input.ImageID, input.ImageVersion, currentVersion(current))
	}
	if err := input.Box.Validate(imageRecord.Width, imageRecord.Height); err != nil {
		return Candidate{}, err
	}
	input.BatchID = strings.TrimSpace(input.BatchID)
	if input.BatchID == "" {
		input.BatchID = imageRecord.BatchID
	}
	input.ModelVersion = strings.TrimSpace(input.ModelVersion)
	if input.ModelVersion == "" {
		return Candidate{}, fmt.Errorf("%w: model version is required", ErrInvalidInput)
	}
	if input.Source == "" {
		input.Source = "model"
	}
	if input.ID == "" {
		input.ID = makeID("CD", input.ImageID, fmt.Sprintf("%d", input.ImageVersion),
			input.Category, input.Box.String(), input.ModelVersion)
	}
	if _, exists := s.CandidateByID(input.ID); exists {
		return Candidate{}, fmt.Errorf("%w: candidate %s already exists", ErrInvalidInput, input.ID)
	}
	candidate := Candidate{
		ID:           input.ID,
		ImageID:      input.ImageID,
		ImageVersion: input.ImageVersion,
		ImageSHA256:  imageRecord.SHA256,
		BatchID:      input.BatchID,
		Category:     input.Category,
		Confidence:   input.Confidence,
		Box:          input.Box,
		ModelVersion: input.ModelVersion,
		Source:       input.Source,
		CreatedAt:    now.UTC(),
	}
	s.Candidates = append(s.Candidates, candidate)
	return candidate, nil
}

func currentVersion(image *Image) int {
	if image == nil {
		return 0
	}
	return image.Version
}

func (s *Service) RecordReview(input ReviewInput) (ReviewResult, error) {
	var result ReviewResult
	err := s.Update(func(store *Store) error {
		review, conflict, err := store.recordReview(input, s.now())
		if err != nil {
			return err
		}
		result = ReviewResult{Review: review, Conflict: conflict}
		return nil
	})
	return result, err
}

func (s *Store) recordReview(input ReviewInput, now time.Time) (Review, *Conflict, error) {
	input.CandidateID = strings.TrimSpace(input.CandidateID)
	input.Label = canonicalLabel(input.Label)
	input.OperatorID = strings.TrimSpace(input.OperatorID)
	if input.CandidateID == "" || input.Label == "" || input.OperatorID == "" {
		return Review{}, nil, fmt.Errorf("%w: candidate, label and operator are required", ErrInvalidInput)
	}
	if input.DefectDisposition == DispositionNone {
		input.DefectDisposition = DispositionAccept
	}
	if !input.DefectDisposition.valid() || !input.ImageVerdict.valid() {
		return Review{}, nil, fmt.Errorf("%w: invalid disposition", ErrInvalidInput)
	}
	if input.LabelSource == "" {
		input.LabelSource = SourceManualReview
	}
	if input.LabelSource == SourceAdjudication {
		return Review{}, nil, fmt.Errorf("%w: use adjudicate for adjudication labels", ErrInvalidInput)
	}
	if _, err := ParseLabelSource(string(input.LabelSource)); err != nil {
		return Review{}, nil, err
	}
	candidate, ok := s.CandidateByID(input.CandidateID)
	if !ok {
		return Review{}, nil, fmt.Errorf("%w: candidate %s", ErrNotFound, input.CandidateID)
	}
	imageRecord, ok := s.ImageVersion(candidate.ImageID, candidate.ImageVersion)
	if !ok || imageRecord.SHA256 != candidate.ImageSHA256 {
		return Review{}, nil, fmt.Errorf("%w: candidate is not bound to a registered original",
			ErrImageVersion)
	}
	if current, ok := s.CurrentImage(candidate.ImageID); !ok || current.Version != candidate.ImageVersion {
		return Review{}, nil, fmt.Errorf("%w: original image %s has advanced beyond v%d",
			ErrStaleImageVersion, candidate.ImageID, candidate.ImageVersion)
	}
	if conflict, pending := s.PendingConflict(candidate.ID); pending {
		return Review{}, nil, fmt.Errorf("%w: %s", ErrConflictPending, conflict.ID)
	}
	if input.OriginalBox.IsZero() {
		input.OriginalBox = candidate.Box
	}
	if err := input.OriginalBox.Validate(imageRecord.Width, imageRecord.Height); err != nil {
		return Review{}, nil, err
	}
	if input.Zoom != nil {
		if input.Zoom.Scale < 1 || input.Zoom.Width < 1 || input.Zoom.Height < 1 {
			return Review{}, nil, fmt.Errorf("%w: invalid zoom binding", ErrInvalidInput)
		}
		if err := input.Zoom.Box.Validate(imageRecord.Width, imageRecord.Height); err != nil {
			return Review{}, nil, err
		}
		if input.Zoom.Width != input.Zoom.Box.Width*input.Zoom.Scale ||
			input.Zoom.Height != input.Zoom.Box.Height*input.Zoom.Scale {
			return Review{}, nil, fmt.Errorf("%w: zoom size does not match region and scale",
				ErrInvalidInput)
		}
	}
	review := Review{
		ID: makeID("RV", candidate.ID, input.OperatorID, input.Label,
			string(input.DefectDisposition), string(input.LabelSource), now.Format(time.RFC3339Nano)),
		CandidateID:       candidate.ID,
		ImageID:           candidate.ImageID,
		ImageVersion:      candidate.ImageVersion,
		ImageSHA256:       candidate.ImageSHA256,
		Label:             input.Label,
		DefectDisposition: input.DefectDisposition,
		ImageVerdict:      input.ImageVerdict,
		LabelSource:       input.LabelSource,
		OperatorID:        input.OperatorID,
		OriginalBox:       input.OriginalBox,
		Zoom:              input.Zoom,
		Note:              strings.TrimSpace(input.Note),
		Status:            LabelConfirmed,
		CreatedAt:         now.UTC(),
	}

	involved := s.confirmedReviewsFor(candidate.ID)
	var conflict *Conflict
	for _, prior := range involved {
		if prior.Label != review.Label || prior.DefectDisposition != review.DefectDisposition {
			conflict = s.openConflict(candidate, involved, review, now)
			review.Status = LabelConflict
			for i := range s.Reviews {
				if reviewsContains(involved, s.Reviews[i].ID) {
					s.Reviews[i].Status = LabelConflict
				}
			}
			break
		}
	}
	s.Reviews = append(s.Reviews, review)
	if conflict != nil {
		s.Conflicts = append(s.Conflicts, *conflict)
	}
	if input.ImageVerdict != DispositionNone {
		imageRecord.ManualVerdict = input.ImageVerdict
		imageRecord.VerdictBy = input.OperatorID
		imageRecord.VerdictAt = timePointer(now.UTC())
	}
	return review, conflict, nil
}

func (d Disposition) valid() bool {
	switch d {
	case DispositionNone, DispositionAccept, DispositionRework, DispositionScrap:
		return true
	default:
		return false
	}
}

func (s *Store) confirmedReviewsFor(candidateID string) []Review {
	reviews := make([]Review, 0)
	for _, review := range s.Reviews {
		if review.CandidateID == candidateID && review.Status == LabelConfirmed {
			reviews = append(reviews, review)
		}
	}
	return reviews
}

func (s *Store) openConflict(candidate *Candidate, involved []Review, incoming Review, now time.Time) *Conflict {
	all := append(append([]Review{}, involved...), incoming)
	sort.Slice(all, func(i, j int) bool {
		if all[i].CreatedAt.Equal(all[j].CreatedAt) {
			return all[i].ID < all[j].ID
		}
		return all[i].CreatedAt.Before(all[j].CreatedAt)
	})
	ids := make([]string, 0, len(all))
	labels := make([]string, 0, len(all))
	dispositions := make([]Disposition, 0, len(all))
	for _, review := range all {
		ids = append(ids, review.ID)
		labels = append(labels, review.Label)
		dispositions = append(dispositions, review.DefectDisposition)
	}
	return &Conflict{
		ID:                   makeID("CF", candidate.ID, strings.Join(ids, ",")),
		CandidateID:          candidate.ID,
		ImageID:              candidate.ImageID,
		ImageVersion:         candidate.ImageVersion,
		ImageSHA256:          candidate.ImageSHA256,
		OriginalBox:          candidate.Box,
		ReviewIDs:            ids,
		ProposedLabels:       labels,
		ProposedDispositions: dispositions,
		Status:               ConflictPending,
		OpenedAt:             now.UTC(),
	}
}

func reviewsContains(reviews []Review, id string) bool {
	for _, review := range reviews {
		if review.ID == id {
			return true
		}
	}
	return false
}

func (s *Service) Adjudicate(input AdjudicateInput) (Review, error) {
	var result Review
	err := s.Update(func(store *Store) error {
		review, err := store.adjudicate(input, s.now())
		if err != nil {
			return err
		}
		result = review
		return nil
	})
	return result, err
}

func (s *Store) adjudicate(input AdjudicateInput, now time.Time) (Review, error) {
	input.ConflictID = strings.TrimSpace(input.ConflictID)
	input.Label = canonicalLabel(input.Label)
	input.OperatorID = strings.TrimSpace(input.OperatorID)
	if input.ConflictID == "" || input.Label == "" || input.OperatorID == "" {
		return Review{}, fmt.Errorf("%w: conflict, label and operator are required", ErrInvalidInput)
	}
	if input.DefectDisposition == DispositionNone {
		input.DefectDisposition = DispositionAccept
	}
	if !input.DefectDisposition.valid() || !input.ImageVerdict.valid() {
		return Review{}, fmt.Errorf("%w: invalid disposition", ErrInvalidInput)
	}
	conflict, ok := s.ConflictByID(input.ConflictID)
	if !ok {
		return Review{}, fmt.Errorf("%w: %s", ErrConflictNotFound, input.ConflictID)
	}
	if conflict.Status == ConflictResolved {
		return Review{}, fmt.Errorf("%w: %s", ErrConflictResolved, input.ConflictID)
	}
	candidate, ok := s.CandidateByID(conflict.CandidateID)
	if !ok {
		return Review{}, fmt.Errorf("%w: candidate %s", ErrNotFound, conflict.CandidateID)
	}
	imageRecord, ok := s.ImageVersion(conflict.ImageID, conflict.ImageVersion)
	if !ok || imageRecord.SHA256 != conflict.ImageSHA256 ||
		candidate.ImageSHA256 != conflict.ImageSHA256 {
		return Review{}, fmt.Errorf("%w: conflict is not bound to the registered original", ErrImageVersion)
	}
	if current, ok := s.CurrentImage(conflict.ImageID); !ok || current.Version != conflict.ImageVersion {
		return Review{}, fmt.Errorf("%w: conflict original %s v%d is stale",
			ErrStaleImageVersion, conflict.ImageID, conflict.ImageVersion)
	}
	review := Review{
		ID: makeID("RV", conflict.ID, input.OperatorID, input.Label,
			string(input.DefectDisposition), string(SourceAdjudication),
			now.Format(time.RFC3339Nano)),
		CandidateID:       candidate.ID,
		ImageID:           conflict.ImageID,
		ImageVersion:      conflict.ImageVersion,
		ImageSHA256:       conflict.ImageSHA256,
		Label:             input.Label,
		DefectDisposition: input.DefectDisposition,
		ImageVerdict:      input.ImageVerdict,
		LabelSource:       SourceAdjudication,
		OperatorID:        input.OperatorID,
		OriginalBox:       conflict.OriginalBox,
		Note:              strings.TrimSpace(input.Note),
		Status:            LabelConfirmed,
		CreatedAt:         now.UTC(),
	}
	conflict.Status = ConflictResolved
	conflict.ResolvedAt = timePointer(now.UTC())
	conflict.AdjudicationReviewID = review.ID
	conflict.ResolutionNote = strings.TrimSpace(input.Note)
	s.Reviews = append(s.Reviews, review)
	if input.ImageVerdict != DispositionNone {
		imageRecord.ManualVerdict = input.ImageVerdict
		imageRecord.VerdictBy = input.OperatorID
		imageRecord.VerdictAt = timePointer(now.UTC())
	}
	return review, nil
}
