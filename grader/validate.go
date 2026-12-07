package grader

import (
	"fmt"
	"math"
	"strings"
)

type Issue struct {
	Code        string `json:"code"`
	Message     string `json:"message"`
	AnswerID    string `json:"answer_id,omitempty"`
	DimensionID string `json:"dimension_id,omitempty"`
}

func (i Issue) String() string {
	context := ""
	if i.AnswerID != "" {
		context = " answer=" + i.AnswerID
	}
	if i.DimensionID != "" {
		context += " dimension=" + i.DimensionID
	}
	return fmt.Sprintf("%s%s: %s", i.Code, context, i.Message)
}

type ValidationCheck struct {
	Name   string  `json:"name"`
	Passed bool    `json:"passed"`
	Issues []Issue `json:"issues"`
}

type PreflightReport struct {
	OK      bool              `json:"ok"`
	Checks  []ValidationCheck `json:"checks"`
	Issues  []Issue           `json:"issues,omitempty"`
	Summary string            `json:"summary"`
}

func Preflight(rubric Rubric, answers []Answer, adjustments []TeacherAdjustment) PreflightReport {
	checks := []ValidationCheck{
		{
			Name:   "rubric_structure",
			Passed: true,
			Issues: validateRubricStructure(rubric),
		},
		{
			Name:   "dimension_overlap",
			Passed: true,
			Issues: validateDimensionOverlap(rubric),
		},
		{
			Name:   "answer_evidence_gaps",
			Passed: true,
			Issues: validateAnswerEvidence(rubric, answers),
		},
		{
			Name:   "teacher_adjustments",
			Passed: true,
			Issues: validateAdjustments(answers, adjustments),
		},
	}

	report := PreflightReport{OK: true}
	for i := range checks {
		checks[i].Passed = len(checks[i].Issues) == 0
		if !checks[i].Passed {
			report.OK = false
			report.Issues = append(report.Issues, checks[i].Issues...)
		}
	}
	report.Checks = checks
	if report.OK {
		report.Summary = "rubric breakdown and answer evidence are ready"
	} else {
		report.Summary = fmt.Sprintf("%d preflight issue(s) must be resolved", len(report.Issues))
	}
	return report
}

func validateRubricStructure(rubric Rubric) []Issue {
	var issues []Issue
	if strings.TrimSpace(rubric.ID) == "" {
		issues = append(issues, Issue{Code: "rubric_id_empty", Message: "rubric id is required"})
	}
	if len(rubric.Dimensions) == 0 {
		issues = append(issues, Issue{Code: "rubric_dimensions_empty", Message: "at least one dimension is required"})
	}
	if !finite(rubric.PassScore) || rubric.PassScore < 0 || rubric.PassScore > 100 {
		issues = append(issues, Issue{
			Code:    "rubric_pass_score_range",
			Message: "pass score must be finite and between 0 and 100",
		})
	}
	if !finite(rubric.HiddenScoreTolerance) || rubric.HiddenScoreTolerance < 0 {
		issues = append(issues, Issue{
			Code:    "rubric_hidden_tolerance",
			Message: "hidden score tolerance must be finite and non-negative",
		})
	}

	seenIDs := make(map[string]bool)
	for _, dimension := range rubric.Dimensions {
		if strings.TrimSpace(dimension.ID) == "" {
			issues = append(issues, Issue{Code: "dimension_id_empty", Message: "dimension id is required"})
			continue
		}
		if seenIDs[dimension.ID] {
			issues = append(issues, Issue{
				Code:        "dimension_duplicate_id",
				Message:     "dimension id is duplicated",
				DimensionID: dimension.ID,
			})
		}
		seenIDs[dimension.ID] = true

		if !finite(dimension.MaxScore) || dimension.MaxScore <= 0 {
			issues = append(issues, Issue{
				Code:        "dimension_max_score",
				Message:     "max score must be positive",
				DimensionID: dimension.ID,
			})
		}
		if !finite(dimension.Weight) || dimension.Weight <= 0 {
			issues = append(issues, Issue{
				Code:        "dimension_weight",
				Message:     "weight must be positive",
				DimensionID: dimension.ID,
			})
		}
		if !finite(dimension.MinCoverage) || dimension.MinCoverage < 0 || dimension.MinCoverage > 1 {
			issues = append(issues, Issue{
				Code:        "dimension_min_coverage",
				Message:     "minimum coverage must be finite and between 0 and 1",
				DimensionID: dimension.ID,
			})
		}
		if len(dimension.EvidenceKeys) == 0 {
			issues = append(issues, Issue{
				Code:        "dimension_evidence_keys_empty",
				Message:     "dimension must declare at least one evidence key",
				DimensionID: dimension.ID,
			})
		}
	}
	return issues
}

func validateDimensionOverlap(rubric Rubric) []Issue {
	var issues []Issue
	owners := make(map[string]string)
	labels := make(map[string]string)

	for _, dimension := range rubric.Dimensions {
		normalizedLabel := normalizeKey(dimension.Label)
		if normalizedLabel != "" {
			if owner, exists := labels[normalizedLabel]; exists {
				issues = append(issues, Issue{
					Code:        "dimension_label_overlap",
					Message:     fmt.Sprintf("label overlaps with dimension %q", owner),
					DimensionID: dimension.ID,
				})
			} else {
				labels[normalizedLabel] = dimension.ID
			}
		}
		for _, key := range dimension.EvidenceKeys {
			normalized := normalizeKey(key)
			if normalized == "" {
				issues = append(issues, Issue{
					Code:        "dimension_evidence_key_empty",
					Message:     "evidence key cannot be empty",
					DimensionID: dimension.ID,
				})
				continue
			}
			if owner, exists := owners[normalized]; exists {
				issues = append(issues, Issue{
					Code:        "dimension_overlap",
					Message:     fmt.Sprintf("evidence key %q is also owned by dimension %q", key, owner),
					DimensionID: dimension.ID,
				})
				continue
			}
			owners[normalized] = dimension.ID
		}
	}
	return issues
}

func validateAnswerEvidence(rubric Rubric, answers []Answer) []Issue {
	var issues []Issue
	dimensions := make(map[string]Dimension, len(rubric.Dimensions))
	for _, dimension := range rubric.Dimensions {
		dimensions[dimension.ID] = dimension
	}

	seenAnswers := make(map[string]bool)
	for _, answer := range answers {
		if strings.TrimSpace(answer.ID) == "" {
			issues = append(issues, Issue{Code: "answer_id_empty", Message: "answer id is required"})
			continue
		}
		if seenAnswers[answer.ID] {
			issues = append(issues, Issue{
				Code: "answer_duplicate_id", Message: "answer id is duplicated", AnswerID: answer.ID,
			})
		}
		seenAnswers[answer.ID] = true

		seenEvidence := make(map[string]bool)
		for _, evidence := range answer.Evidence {
			_, known := dimensions[evidence.DimensionID]
			if !known {
				issues = append(issues, Issue{
					Code:        "evidence_unknown_dimension",
					Message:     "evidence references an unknown dimension",
					AnswerID:    answer.ID,
					DimensionID: evidence.DimensionID,
				})
				continue
			}
			if seenEvidence[evidence.DimensionID] {
				issues = append(issues, Issue{
					Code:        "evidence_duplicate_dimension",
					Message:     "dimension has more than one evidence record",
					AnswerID:    answer.ID,
					DimensionID: evidence.DimensionID,
				})
			}
			seenEvidence[evidence.DimensionID] = true

			if !finite(evidence.Coverage) || evidence.Coverage < 0 || evidence.Coverage > 1 {
				issues = append(issues, Issue{
					Code:        "evidence_coverage_range",
					Message:     "coverage must be finite and between 0 and 1",
					AnswerID:    answer.ID,
					DimensionID: evidence.DimensionID,
				})
			}
			if strings.TrimSpace(evidence.Quote) == "" {
				issues = append(issues, Issue{
					Code:        "evidence_gap",
					Message:     "evidence quote is empty",
					AnswerID:    answer.ID,
					DimensionID: evidence.DimensionID,
				})
			}
		}

		for _, dimension := range rubric.Dimensions {
			if dimension.Required && !seenEvidence[dimension.ID] {
				issues = append(issues, Issue{
					Code:        "evidence_gap",
					Message:     "required dimension has no evidence",
					AnswerID:    answer.ID,
					DimensionID: dimension.ID,
				})
			}
		}
	}
	return issues
}

func validateAdjustments(answers []Answer, adjustments []TeacherAdjustment) []Issue {
	var issues []Issue
	known := make(map[string]bool, len(answers))
	for _, answer := range answers {
		known[answer.ID] = true
	}
	seen := make(map[string]bool)
	for _, adjustment := range adjustments {
		if !known[adjustment.AnswerID] {
			issues = append(issues, Issue{
				Code:     "adjustment_unknown_answer",
				Message:  "teacher adjustment references an unknown answer",
				AnswerID: adjustment.AnswerID,
			})
		}
		if seen[adjustment.AnswerID] {
			issues = append(issues, Issue{
				Code:     "adjustment_duplicate_answer",
				Message:  "answer has more than one teacher adjustment",
				AnswerID: adjustment.AnswerID,
			})
		}
		seen[adjustment.AnswerID] = true
		if !finite(adjustment.Manual.Score) || adjustment.Manual.Score < 0 || adjustment.Manual.Score > 100 {
			issues = append(issues, Issue{
				Code:     "adjustment_score_range",
				Message:  "manual score must be finite and between 0 and 100",
				AnswerID: adjustment.AnswerID,
			})
		}
		if strings.TrimSpace(adjustment.Manual.Reason) == "" {
			issues = append(issues, Issue{
				Code:     "adjustment_reason_empty",
				Message:  "manual adjustment requires a reason",
				AnswerID: adjustment.AnswerID,
			})
		}
	}
	return issues
}

func normalizeKey(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(value), ""))
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
