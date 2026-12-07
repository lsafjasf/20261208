package grader

import (
	"fmt"
	"time"
)

type qualityProfile struct {
	Name          string
	Quality       string
	Core          float64
	Reasoning     float64
	Communication float64
	Extension     float64
	HasExtension  bool
}

var mockProfiles = []qualityProfile{
	{Name: "优秀", Quality: "excellent", Core: 0.95, Reasoning: 0.92, Communication: 0.90, Extension: 0.95, HasExtension: true},
	{Name: "良好", Quality: "good", Core: 0.85, Reasoning: 0.80, Communication: 0.82, Extension: 0.0, HasExtension: false},
	{Name: "良好拓展", Quality: "good_with_extension", Core: 0.84, Reasoning: 0.79, Communication: 0.81, Extension: 0.74, HasExtension: true},
	{Name: "及格边缘", Quality: "borderline", Core: 0.72, Reasoning: 0.68, Communication: 0.71, Extension: 0.0, HasExtension: false},
	{Name: "薄弱", Quality: "weak", Core: 0.58, Reasoning: 0.53, Communication: 0.57, Extension: 0.55, HasExtension: true},
	{Name: "待改进", Quality: "unsatisfactory", Core: 0.42, Reasoning: 0.38, Communication: 0.45, Extension: 0.0, HasExtension: false},
}

func MockProfileNames() []string {
	names := make([]string, 0, len(mockProfiles))
	for _, profile := range mockProfiles {
		names = append(names, profile.Name)
	}
	return names
}

func BuildMockScenario() Scenario {
	baseline := Rubric{
		ID:                   "rubric-v1",
		Label:                "论证写作基线标准",
		PassScore:            60,
		HiddenScoreTolerance: 1.0,
		Dimensions: []Dimension{
			{
				ID:           "core",
				Label:        "核心论点",
				MaxScore:     50,
				Weight:       1,
				MinCoverage:  0.50,
				Required:     true,
				EvidenceKeys: []string{"thesis"},
			},
			{
				ID:           "reasoning",
				Label:        "论证链条",
				MaxScore:     30,
				Weight:       1,
				MinCoverage:  0.50,
				Required:     true,
				EvidenceKeys: []string{"logic"},
			},
			{
				ID:           "communication",
				Label:        "表达与结构",
				MaxScore:     20,
				Weight:       1,
				MinCoverage:  0.50,
				Required:     true,
				EvidenceKeys: []string{"structure"},
			},
			{
				ID:           "extension",
				Label:        "拓展迁移",
				MaxScore:     10,
				Weight:       0.50,
				MinCoverage:  0.60,
				Required:     false,
				EvidenceKeys: []string{"transfer"},
			},
		},
	}
	proposed := baseline
	proposed.Dimensions = append([]Dimension(nil), baseline.Dimensions...)
	proposed.ID = "rubric-v2"
	proposed.Label = "论证写作新标准（提高拓展迁移权重）"
	for i := range proposed.Dimensions {
		if proposed.Dimensions[i].ID == "extension" {
			proposed.Dimensions[i].Weight = 0.75
		}
	}

	classAnswers := []Answer{
		mockAnswer("A01", "S01", ScopeClass, mockProfiles[0]),
		mockAnswer("A02", "S02", ScopeClass, mockProfiles[2]),
		mockAnswer("A03", "S03", ScopeClass, mockProfiles[3]),
		mockAnswer("A04", "S04", ScopeClass, mockProfiles[4]),
		mockAnswer("A05", "S05", ScopeClass, mockProfiles[1]),
		mockAnswer("A06", "S06", ScopeClass, mockProfiles[0]),
		mockAnswer("A07", "S07", ScopeClass, mockProfiles[4]),
		mockAnswer("A08", "S08", ScopeClass, mockProfiles[1]),
	}

	hiddenSamples := []HiddenSample{
		hiddenSample("H01", "S90", mockProfiles[0], 93, 96, true),
		hiddenSample("H02", "S91", mockProfiles[2], 78, 82, true),
		hiddenSample("H03", "S92", mockProfiles[4], 53, 57, false),
		hiddenSample("H04", "S93", mockProfiles[3], 68, 73, true),
		hiddenSample("H05", "S94", mockProfiles[5], 39, 44, false),
	}

	baseTime := time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC)
	adjustments := []TeacherAdjustment{
		{
			AnswerID: "A02",
			Manual: ManualGrade{
				Score:      84,
				Reason:     "教师复核：拓展案例与题干关联可接受，调高 2 分",
				Teacher:    "Teacher Li",
				RecordedAt: baseTime,
			},
		},
	}
	results := make(map[string]Result, len(classAnswers))
	for _, answer := range classAnswers {
		grade := AssessAnswer(baseline, answer)
		results[answer.ID] = Result{
			AnswerID:        answer.ID,
			AutoScore:       grade.Score,
			FinalScore:      grade.Score,
			RubricVersionID: "v1",
			UpdatedAt:       baseTime,
		}
	}
	for _, adjustment := range adjustments {
		result := results[adjustment.AnswerID]
		manual := adjustment.Manual
		result.Manual = &manual
		result.FinalScore = manual.Score
		results[adjustment.AnswerID] = result
	}
	confirmed := results["A06"]
	confirmed.Confirmed = true
	results["A06"] = confirmed
	borderlineConfirmed := results["A03"]
	borderlineConfirmed.Confirmed = true
	results["A03"] = borderlineConfirmed

	current := VersionBundle{
		ID:                 "v1",
		CreatedAt:          baseTime,
		Author:             "assessment-team",
		Note:               "基线阈值与人工复核记录成组归档",
		Rubric:             baseline,
		TeacherAdjustments: adjustments,
		HiddenSamples:      hiddenSamples,
	}
	proposedVersion := VersionBundle{
		ID:                 "v2",
		ParentID:           "v1",
		CreatedAt:          baseTime.Add(30 * time.Minute),
		Author:             "assessment-team",
		Note:               "提高拓展迁移权重；仅在隐藏样本一致后生效",
		Rubric:             proposed,
		TeacherAdjustments: adjustments,
		HiddenSamples:      hiddenSamples,
	}
	return Scenario{
		CurrentVersion:  current,
		ProposedVersion: proposedVersion,
		ClassAnswers:    classAnswers,
		InitialResults:  results,
	}
}

func mockAnswer(id, student, scope string, profile qualityProfile) Answer {
	answer := Answer{
		ID:      id,
		Student: student,
		Scope:   scope,
		Quality: profile.Quality,
		Evidence: []Evidence{
			{
				DimensionID: "core",
				Coverage:    profile.Core,
				Quote:       fmt.Sprintf("%s答卷：中心论点明确，证据覆盖 %.0f%%。", profile.Name, profile.Core*100),
			},
			{
				DimensionID: "reasoning",
				Coverage:    profile.Reasoning,
				Quote:       fmt.Sprintf("%s答卷：推理层次完整度为 %.0f%%；存在可追溯的论证步骤。", profile.Name, profile.Reasoning*100),
			},
			{
				DimensionID: "communication",
				Coverage:    profile.Communication,
				Quote:       fmt.Sprintf("%s答卷：段落结构覆盖 %.0f%%。", profile.Name, profile.Communication*100),
			},
		},
	}
	if profile.HasExtension {
		answer.Evidence = append(answer.Evidence, Evidence{
			DimensionID: "extension",
			Coverage:    profile.Extension,
			Quote:       fmt.Sprintf("%s答卷：迁移案例覆盖 %.0f%%。", profile.Name, profile.Extension*100),
		})
	}
	return answer
}

func hiddenSample(
	id string,
	student string,
	profile qualityProfile,
	expectedMin float64,
	expectedMax float64,
	expectedPass bool,
) HiddenSample {
	return HiddenSample{
		Answer:       mockAnswer(id, student, ScopeHidden, profile),
		ExpectedMin:  expectedMin,
		ExpectedMax:  expectedMax,
		ExpectedPass: expectedPass,
	}
}
