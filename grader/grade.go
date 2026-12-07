package grader

import (
	"fmt"
	"math"
)

type DimensionAssessment struct {
	DimensionID string  `json:"dimension_id"`
	Coverage    float64 `json:"coverage"`
	Points      float64 `json:"points"`
	MinMet      bool    `json:"min_met"`
}

type GradeAssessment struct {
	AnswerID        string                `json:"answer_id"`
	Score           float64               `json:"score"`
	Pass            bool                  `json:"pass"`
	RubricID        string                `json:"rubric_id"`
	Dimensions      []DimensionAssessment `json:"dimensions"`
	MissingRequired []string              `json:"missing_required,omitempty"`
}

func AssessAnswer(rubric Rubric, answer Answer) GradeAssessment {
	evidenceByDimension := make(map[string]Evidence, len(answer.Evidence))
	for _, evidence := range answer.Evidence {
		evidenceByDimension[evidence.DimensionID] = evidence
	}

	assessment := GradeAssessment{
		AnswerID: answer.ID,
		RubricID: rubric.ID,
		Pass:     true,
	}
	var earned, possible float64

	for _, dimension := range rubric.Dimensions {
		evidence, present := evidenceByDimension[dimension.ID]
		if !present {
			if dimension.Required {
				assessment.Pass = false
				assessment.MissingRequired = append(assessment.MissingRequired, dimension.ID)
			}
			continue
		}
		coverage := clamp01(evidence.Coverage)
		points := dimension.MaxScore * coverage
		weightedPossible := dimension.MaxScore * dimension.Weight
		earned += points * dimension.Weight
		possible += weightedPossible

		minMet := coverage >= dimension.MinCoverage
		if !minMet {
			assessment.Pass = false
		}
		assessment.Dimensions = append(assessment.Dimensions, DimensionAssessment{
			DimensionID: dimension.ID,
			Coverage:    coverage,
			Points:      round2(points),
			MinMet:      minMet,
		})
	}

	if possible > 0 {
		assessment.Score = round2(100 * earned / possible)
	}
	if assessment.Score < rubric.PassScore {
		assessment.Pass = false
	}
	return assessment
}

func clamp01(value float64) float64 {
	return math.Max(0, math.Min(1, value))
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

func (a GradeAssessment) VerifyConsistency(sample HiddenSample, tolerance float64) (bool, []string) {
	var reasons []string

	low := sample.ExpectedMin - tolerance
	high := sample.ExpectedMax + tolerance
	if a.Score < low || a.Score > high {
		reasons = append(reasons, fmt.Sprintf(
			"score %.2f is outside expected [%.2f, %.2f] with tolerance %.2f",
			a.Score, sample.ExpectedMin, sample.ExpectedMax, tolerance,
		))
	}
	if a.Pass != sample.ExpectedPass {
		reasons = append(reasons, fmt.Sprintf(
			"pass=%t, expected pass=%t", a.Pass, sample.ExpectedPass,
		))
	}
	return len(reasons) == 0, reasons
}
