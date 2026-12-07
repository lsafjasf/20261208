package grader

import (
	"fmt"
	"math"
	"slices"
	"time"
)

type RubricDiff struct {
	AddedDimensions   []string `json:"added_dimensions"`
	RemovedDimensions []string `json:"removed_dimensions"`
	ChangedDimensions []string `json:"changed_dimensions"`
	PassScoreChanged  bool     `json:"pass_score_changed"`
}

func (d RubricDiff) Empty() bool {
	return len(d.AddedDimensions) == 0 &&
		len(d.RemovedDimensions) == 0 &&
		len(d.ChangedDimensions) == 0 &&
		!d.PassScoreChanged
}

func DiffRubrics(oldRubric, newRubric Rubric) RubricDiff {
	oldDimensions := make(map[string]Dimension, len(oldRubric.Dimensions))
	newDimensions := make(map[string]Dimension, len(newRubric.Dimensions))
	for _, dimension := range oldRubric.Dimensions {
		oldDimensions[dimension.ID] = dimension
	}
	for _, dimension := range newRubric.Dimensions {
		newDimensions[dimension.ID] = dimension
	}

	diff := RubricDiff{
		PassScoreChanged: math.Abs(oldRubric.PassScore-newRubric.PassScore) > 0.0001,
	}
	for id, previous := range oldDimensions {
		current, exists := newDimensions[id]
		if !exists {
			diff.RemovedDimensions = append(diff.RemovedDimensions, id)
			continue
		}
		if !sameDimension(previous, current) {
			diff.ChangedDimensions = append(diff.ChangedDimensions, id)
		}
	}
	for id := range newDimensions {
		if _, exists := oldDimensions[id]; !exists {
			diff.AddedDimensions = append(diff.AddedDimensions, id)
		}
	}
	slices.Sort(diff.AddedDimensions)
	slices.Sort(diff.RemovedDimensions)
	slices.Sort(diff.ChangedDimensions)
	return diff
}

func sameDimension(a, b Dimension) bool {
	if a.ID != b.ID || a.Label != b.Label || a.Required != b.Required {
		return false
	}
	if math.Abs(a.MaxScore-b.MaxScore) > 0.0001 ||
		math.Abs(a.Weight-b.Weight) > 0.0001 ||
		math.Abs(a.MinCoverage-b.MinCoverage) > 0.0001 {
		return false
	}
	left := slices.Clone(a.EvidenceKeys)
	right := slices.Clone(b.EvidenceKeys)
	slices.Sort(left)
	slices.Sort(right)
	return slices.Equal(left, right)
}

func AffectedBy(diff RubricDiff, answer Answer) bool {
	if diff.PassScoreChanged {
		return true
	}
	changed := make(map[string]bool)
	for _, id := range diff.AddedDimensions {
		changed[id] = true
	}
	for _, id := range diff.RemovedDimensions {
		changed[id] = true
	}
	for _, id := range diff.ChangedDimensions {
		changed[id] = true
	}
	for _, evidence := range answer.Evidence {
		if changed[evidence.DimensionID] {
			return true
		}
	}
	return false
}

type HiddenSampleOutcome struct {
	SampleID     string          `json:"sample_id"`
	Quality      string          `json:"quality"`
	ExpectedMin  float64         `json:"expected_min"`
	ExpectedMax  float64         `json:"expected_max"`
	ExpectedPass bool            `json:"expected_pass"`
	ActualScore  float64         `json:"actual_score"`
	ActualPass   bool            `json:"actual_pass"`
	Consistent   bool            `json:"consistent"`
	Reasons      []string        `json:"reasons,omitempty"`
	Grade        GradeAssessment `json:"grade"`
}

type HiddenGateReport struct {
	VersionID       string                `json:"version_id"`
	RubricID        string                `json:"rubric_id"`
	Tolerance       float64               `json:"tolerance"`
	PreflightOK     bool                  `json:"preflight_ok"`
	Consistent      bool                  `json:"consistent"`
	Decision        string                `json:"decision"`
	BlockingReasons []string              `json:"blocking_reasons,omitempty"`
	Results         []HiddenSampleOutcome `json:"results"`
}

func EvaluateHiddenSamples(
	version VersionBundle,
	preflight PreflightReport,
) HiddenGateReport {
	report := HiddenGateReport{
		VersionID:   version.ID,
		RubricID:    version.Rubric.ID,
		Tolerance:   version.Rubric.HiddenScoreTolerance,
		PreflightOK: preflight.OK,
		Consistent:  true,
	}
	if !preflight.OK {
		report.Consistent = false
		for _, issue := range preflight.Issues {
			report.BlockingReasons = append(report.BlockingReasons, issue.String())
		}
	}
	if len(version.HiddenSamples) == 0 {
		report.Consistent = false
		report.BlockingReasons = append(report.BlockingReasons, "hidden sample set is empty")
	}

	for _, sample := range version.HiddenSamples {
		validRange := finite(sample.ExpectedMin) && finite(sample.ExpectedMax) &&
			sample.ExpectedMin >= 0 && sample.ExpectedMax <= 100 &&
			sample.ExpectedMin <= sample.ExpectedMax
		if !validRange {
			report.Consistent = false
			report.BlockingReasons = append(report.BlockingReasons,
				fmt.Sprintf("hidden sample %q has an invalid expected range [%.2f, %.2f]",
					sample.Answer.ID, sample.ExpectedMin, sample.ExpectedMax),
			)
		}
		grade := AssessAnswer(version.Rubric, sample.Answer)
		consistent, reasons := grade.VerifyConsistency(sample, report.Tolerance)
		if !validRange {
			consistent = false
			reasons = append(reasons, "expected score range is invalid")
		}
		if !consistent {
			report.Consistent = false
			report.BlockingReasons = append(report.BlockingReasons,
				fmt.Sprintf("hidden sample %q is inconsistent: %s", sample.Answer.ID, joinReasons(reasons)),
			)
		}
		report.Results = append(report.Results, HiddenSampleOutcome{
			SampleID:     sample.Answer.ID,
			Quality:      sample.Answer.Quality,
			ExpectedMin:  sample.ExpectedMin,
			ExpectedMax:  sample.ExpectedMax,
			ExpectedPass: sample.ExpectedPass,
			ActualScore:  grade.Score,
			ActualPass:   grade.Pass,
			Consistent:   consistent,
			Reasons:      reasons,
			Grade:        grade,
		})
	}
	if report.Consistent {
		report.Decision = "allow_class_reevaluation"
	} else {
		report.Decision = "block_class_reevaluation"
	}
	return report
}

func joinReasons(reasons []string) string {
	if len(reasons) == 0 {
		return "no reason recorded"
	}
	result := reasons[0]
	for _, reason := range reasons[1:] {
		result += "; " + reason
	}
	return result
}

type ScoreTransition struct {
	AnswerID   string  `json:"answer_id"`
	BeforeAuto float64 `json:"before_auto"`
	AfterAuto  float64 `json:"after_auto"`
	BeforePass bool    `json:"before_pass"`
	AfterPass  bool    `json:"after_pass"`
}

type PreservedResult struct {
	AnswerID string  `json:"answer_id"`
	Reason   string  `json:"reason"`
	Score    float64 `json:"score"`
}

type BlockedResult struct {
	AnswerID string `json:"answer_id"`
	Reason   string `json:"reason"`
}

type ClassReevaluationReport struct {
	GatePassed    bool              `json:"gate_passed"`
	Diff          RubricDiff        `json:"diff"`
	AffectedIDs   []string          `json:"affected_ids"`
	Updated       []ScoreTransition `json:"updated"`
	Preserved     []PreservedResult `json:"preserved"`
	Blocked       []BlockedResult   `json:"blocked"`
	UnaffectedIDs []string          `json:"unaffected_ids"`
	Decision      string            `json:"decision"`
}

func ReevaluateAffected(
	oldVersion VersionBundle,
	newVersion VersionBundle,
	answers []Answer,
	results map[string]Result,
	hidden HiddenGateReport,
) (map[string]Result, ClassReevaluationReport) {
	diff := DiffRubrics(oldVersion.Rubric, newVersion.Rubric)
	report := ClassReevaluationReport{
		GatePassed: hidden.Consistent && hidden.PreflightOK,
		Diff:       diff,
	}
	if !report.GatePassed {
		report.Decision = "skipped_hidden_gate_blocked"
		return cloneResults(results), report
	}

	next := cloneResults(results)
	for _, answer := range answers {
		result, hasResult := results[answer.ID]
		if !AffectedBy(diff, answer) {
			report.UnaffectedIDs = append(report.UnaffectedIDs, answer.ID)
			continue
		}
		report.AffectedIDs = append(report.AffectedIDs, answer.ID)
		if !hasResult {
			report.Blocked = append(report.Blocked, BlockedResult{
				AnswerID: answer.ID,
				Reason:   "no historical result to update",
			})
			continue
		}
		if result.Manual != nil {
			report.Preserved = append(report.Preserved, PreservedResult{
				AnswerID: answer.ID,
				Reason:   "manual_grade_locked",
				Score:    result.Final(),
			})
			continue
		}
		if result.Confirmed {
			report.Preserved = append(report.Preserved, PreservedResult{
				AnswerID: answer.ID,
				Reason:   "confirmed_result_locked",
				Score:    result.Final(),
			})
			continue
		}

		grade := AssessAnswer(newVersion.Rubric, answer)
		if len(grade.MissingRequired) > 0 {
			report.Blocked = append(report.Blocked, BlockedResult{
				AnswerID: answer.ID,
				Reason:   "evidence_gap_missing_required_dimension",
			})
			continue
		}
		before := AssessAnswer(oldVersion.Rubric, answer)
		updated := result
		updated.AutoScore = grade.Score
		updated.FinalScore = grade.Score
		updated.RubricVersionID = newVersion.ID
		updated.UpdatedAt = time.Now().UTC()
		next[answer.ID] = updated
		report.Updated = append(report.Updated, ScoreTransition{
			AnswerID:   answer.ID,
			BeforeAuto: before.Score,
			AfterAuto:  grade.Score,
			BeforePass: before.Pass,
			AfterPass:  grade.Pass,
		})
	}
	report.Decision = "reevaluated_affected_answers_only"
	return next, report
}

func cloneResults(results map[string]Result) map[string]Result {
	clone := make(map[string]Result, len(results))
	for id, result := range results {
		if result.Manual != nil {
			manual := *result.Manual
			result.Manual = &manual
		}
		clone[id] = result
	}
	return clone
}

func ApplyTeacherAdjustments(
	results map[string]Result,
	adjustments []TeacherAdjustment,
) map[string]Result {
	next := cloneResults(results)
	for _, adjustment := range adjustments {
		result, exists := next[adjustment.AnswerID]
		if !exists {
			continue
		}
		manual := adjustment.Manual
		result.Manual = &manual
		result.FinalScore = manual.Score
		next[adjustment.AnswerID] = result
	}
	return next
}
