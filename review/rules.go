package review

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

func DefaultRules() Rules {
	return Rules{
		DefaultThreshold: 0.90,
		Categories: map[string]CategoryRule{
			"scratch":       {Threshold: 0.85, Weight: 1.10},
			"stain":         {Threshold: 0.80, Weight: 1.00},
			"dent":          {Threshold: 0.85, Weight: 0.90},
			"burr":          {Threshold: 0.95, Weight: 1.20},
			"contamination": {Threshold: 0.90, Weight: 1.00},
		},
		Batches: map[string]BatchRule{
			"BATCH-STD":    {Threshold: 0.90, Weight: 0.00},
			"BATCH-URGENT": {Threshold: 0.95, Weight: 0.60, ForceReview: true},
		},
		ManualScrapBoost:  2.50,
		ForcedReviewBoost: 0.75,
		MaxQueue:          100,
	}
}

func (r Rules) Validate() error {
	if r.DefaultThreshold < 0 || r.DefaultThreshold > 1 {
		return fmt.Errorf("%w: default_threshold must be within [0,1]", ErrRule)
	}
	if r.ManualScrapBoost < 0 || r.ForcedReviewBoost < 0 {
		return fmt.Errorf("%w: priority boosts must not be negative", ErrRule)
	}
	if r.MaxQueue < 0 {
		return fmt.Errorf("%w: max_queue must not be negative", ErrRule)
	}
	for name, rule := range r.Categories {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("%w: empty category name", ErrRule)
		}
		if rule.Threshold < 0 || rule.Threshold > 1 {
			return fmt.Errorf("%w: category %s threshold out of range", ErrRule, name)
		}
		if rule.Weight < 0 {
			return fmt.Errorf("%w: category %s weight must not be negative", ErrRule, name)
		}
	}
	for name, rule := range r.Batches {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("%w: empty batch name", ErrRule)
		}
		if rule.Threshold < 0 || rule.Threshold > 1 {
			return fmt.Errorf("%w: batch %s threshold out of range", ErrRule, name)
		}
		if rule.Weight < 0 {
			return fmt.Errorf("%w: batch %s weight must not be negative", ErrRule, name)
		}
	}
	return nil
}

type effectiveRule struct {
	Threshold      float64
	CategoryWeight float64
	BatchWeight    float64
	AlwaysReview   bool
	ForceReview    bool
}

func (r Rules) effective(category, batch string) effectiveRule {
	result := effectiveRule{
		Threshold:      r.DefaultThreshold,
		CategoryWeight: 1.0,
	}
	if rule, ok := r.Categories[category]; ok {
		result.Threshold = rule.Threshold
		result.CategoryWeight = rule.Weight
		result.AlwaysReview = rule.AlwaysReview
	}
	if rule, ok := r.Batches[batch]; ok {
		if rule.Threshold > result.Threshold {
			result.Threshold = rule.Threshold
		}
		result.BatchWeight = rule.Weight
		result.ForceReview = rule.ForceReview
	}
	return result
}

func (s *Store) BuildQueue(now time.Time) (QueueSnapshot, error) {
	if err := s.Rules.Validate(); err != nil {
		return QueueSnapshot{}, err
	}
	items := make([]QueueItem, 0)
	for i := range s.Candidates {
		candidate := &s.Candidates[i]
		if !s.IsCurrentCandidate(candidate) {
			continue
		}
		if _, pending := s.PendingConflict(candidate.ID); pending {
			continue
		}
		if _, confirmed := s.LatestConfirmedReview(candidate.ID); confirmed {
			continue
		}
		image, ok := s.ImageVersion(candidate.ImageID, candidate.ImageVersion)
		if !ok {
			continue
		}
		rule := s.Rules.effective(candidate.Category, candidate.BatchID)
		eligible := candidate.Confidence < rule.Threshold ||
			rule.AlwaysReview || rule.ForceReview ||
			image.ManualVerdict == DispositionScrap
		if !eligible {
			continue
		}
		priority := (1.0-candidate.Confidence)*rule.CategoryWeight + rule.BatchWeight
		reasons := make([]string, 0, 4)
		if candidate.Confidence < rule.Threshold {
			reasons = append(reasons, fmt.Sprintf("confidence %.3f < threshold %.3f",
				candidate.Confidence, rule.Threshold))
		}
		if rule.AlwaysReview {
			reasons = append(reasons, "category requires review")
		}
		if rule.ForceReview {
			reasons = append(reasons, "batch forces review")
			priority += s.Rules.ForcedReviewBoost
		}
		boundary := strings.HasPrefix(candidate.Source, "local-mock:boundary")
		if boundary {
			reasons = append(reasons, "boundary image injected by local mock")
		}
		if image.ManualVerdict == DispositionScrap {
			reasons = append(reasons, "image already manually scrapped")
			priority += s.Rules.ManualScrapBoost
		}
		if len(reasons) == 0 {
			reasons = append(reasons, "included by review rule")
		}
		items = append(items, QueueItem{
			CandidateID:   candidate.ID,
			ImageID:       candidate.ImageID,
			ImageVersion:  candidate.ImageVersion,
			BatchID:       candidate.BatchID,
			Category:      candidate.Category,
			Confidence:    candidate.Confidence,
			Box:           candidate.Box,
			Priority:      priority,
			Reasons:       reasons,
			ManualVerdict: image.ManualVerdict,
			BoundaryMock:  boundary,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Priority != items[j].Priority {
			return items[i].Priority > items[j].Priority
		}
		if items[i].Confidence != items[j].Confidence {
			return items[i].Confidence < items[j].Confidence
		}
		return items[i].CandidateID < items[j].CandidateID
	})
	if limit := s.Rules.MaxQueue; limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	for i := range items {
		items[i].Rank = i + 1
	}
	if items == nil {
		items = []QueueItem{}
	}
	return QueueSnapshot{
		GeneratedAt: now.UTC(),
		RulesDigest: digestJSON(s.Rules),
		Items:       items,
	}, nil
}

func (s *Store) TrainingSet(now time.Time) TrainingSet {
	labels := make([]TrainingLabel, 0)
	for i := range s.Candidates {
		candidate := &s.Candidates[i]
		if !s.IsCurrentCandidate(candidate) {
			continue
		}
		if _, pending := s.PendingConflict(candidate.ID); pending {
			continue
		}
		review, ok := s.LatestConfirmedReview(candidate.ID)
		if !ok {
			continue
		}
		labels = append(labels, TrainingLabel{
			ReviewID:          review.ID,
			CandidateID:       candidate.ID,
			ImageID:           review.ImageID,
			ImageVersion:      review.ImageVersion,
			ImageSHA256:       review.ImageSHA256,
			OriginalBox:       review.OriginalBox,
			Label:             review.Label,
			DefectDisposition: review.DefectDisposition,
			ImageVerdict:      review.ImageVerdict,
			LabelSource:       review.LabelSource,
			OperatorID:        review.OperatorID,
			ReviewedAt:        review.CreatedAt,
		})
	}
	sort.Slice(labels, func(i, j int) bool {
		if labels[i].ImageID != labels[j].ImageID {
			return labels[i].ImageID < labels[j].ImageID
		}
		if labels[i].ImageVersion != labels[j].ImageVersion {
			return labels[i].ImageVersion < labels[j].ImageVersion
		}
		return labels[i].CandidateID < labels[j].CandidateID
	})
	return TrainingSet{GeneratedAt: now.UTC(), Labels: labels}
}

func (s *Store) UpgradeModel(modelVersion string, now time.Time) (UpgradeReport, error) {
	modelVersion = strings.TrimSpace(modelVersion)
	if modelVersion == "" {
		return UpgradeReport{}, fmt.Errorf("%w: model version is required", ErrInvalidInput)
	}
	actions := make([]UpgradeAction, 0)
	for i := range s.Candidates {
		candidate := &s.Candidates[i]
		action := UpgradeAction{
			CandidateID:   candidate.ID,
			ImageID:       candidate.ImageID,
			ImageVersion:  candidate.ImageVersion,
			OldCategory:   candidate.Category,
			OldConfidence: candidate.Confidence,
		}
		if !s.IsCurrentCandidate(candidate) {
			action.Action = "skipped"
			action.Reason = "image version is no longer current"
			actions = append(actions, action)
			continue
		}
		if conflict, pending := s.PendingConflict(candidate.ID); pending {
			action.Action = "skipped"
			action.Reason = "conflict pending adjudication: " + conflict.ID
			actions = append(actions, action)
			continue
		}
		if review, confirmed := s.LatestConfirmedReview(candidate.ID); confirmed {
			action.Action = "skipped"
			action.Reason = "confirmed label from " + review.ID
			actions = append(actions, action)
			continue
		}
		category, confidence := mockPrediction(candidate, modelVersion)
		candidate.History = append(candidate.History, Prediction{
			ModelVersion: candidate.ModelVersion,
			Category:     candidate.Category,
			Confidence:   candidate.Confidence,
			Box:          candidate.Box,
			At:           now.UTC(),
		})
		candidate.Category = category
		candidate.Confidence = confidence
		candidate.ModelVersion = modelVersion
		candidate.UpgradedAt = timePointer(now.UTC())
		action.Action = "rejudged"
		action.Reason = "candidate has no confirmed label"
		action.NewCategory = category
		action.NewConfidence = confidence
		actions = append(actions, action)
	}
	return UpgradeReport{
		ModelVersion: modelVersion,
		At:           now.UTC(),
		Actions:      actions,
	}, nil
}

func timePointer(value time.Time) *time.Time {
	return &value
}
