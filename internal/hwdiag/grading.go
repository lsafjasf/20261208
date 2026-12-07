package hwdiag

func findQuestion(questions []Question, id string) *Question {
	for i := range questions {
		if questions[i].ID == id {
			return &questions[i]
		}
	}
	return nil
}

func findVersion(q *Question, version string) *QuestionVersion {
	for i := range q.Versions {
		if q.Versions[i].Version == version {
			return &q.Versions[i]
		}
	}
	return nil
}

func answerKeyMatch(qv *QuestionVersion, normalized string) (bool, string) {
	for _, key := range qv.CorrectAnswers {
		if key == normalized {
			return true, key
		}
	}
	return false, ""
}

func matchPattern(qv *QuestionVersion, normalized string) *Pattern {
	for i := range qv.Patterns {
		if qv.Patterns[i].Match == normalized {
			return &qv.Patterns[i]
		}
	}
	return nil
}

func gradeSubmissions(questions []Question, subs []Submission) []GradingEvidence {
	out := make([]GradingEvidence, 0, len(subs))
	for _, sub := range subs {
		q := findQuestion(questions, sub.QuestionID)
		qv := findVersion(q, "v1")
		ge := GradingEvidence{
			ID:              "grade-" + sub.ID,
			SubmissionID:    sub.ID,
			QuestionID:      sub.QuestionID,
			QuestionVersion: qv.Version,
			GradedAt:        sub.SubmittedAt,
		}
		if rubric, ok := rubricOverrides[sub.ID]; ok {
			ge.Grader = "auto-rubric"
			ge.Score = rubric.score
			ge.MaxScore = rubric.max
			ge.Correct = rubric.score == rubric.max
			ge.Steps = rubric.steps
			ge.Feedback = rubric.feedback
			out = append(out, ge)
			continue
		}
		ge.Grader = "auto"
		ge.MaxScore = 1
		if ok, _ := answerKeyMatch(qv, sub.Normalized); ok {
			ge.Correct, ge.Score, ge.MatchedKey = true, 1, qv.CorrectAnswers[0]
			if fb, has := feedbackOverrides[sub.ID]; has {
				ge.Feedback = fb
			}
		}
		if fb, has := feedbackOverrides[sub.ID]; has && ge.Feedback == "" {
			ge.Feedback = fb
		}
		out = append(out, ge)
	}
	return out
}

type rubricSpec struct {
	score    int
	max      int
	steps    []RubricStep
	feedback string
}

var rubricOverrides = map[string]rubricSpec{
	"sub-s03-q2-v1": {
		score: 2, max: 4, feedback: "移项步骤正确，最终除法结果错误",
		steps: []RubricStep{
			{Step: "移项：3x=18-6", Awarded: 2, Max: 2, Note: "草稿正确得到 3x=12"},
			{Step: "两边除以 3 求 x", Awarded: 0, Max: 2, Note: "写成 x=3，12÷3 计算错误"},
		},
	},
	"sub-s09-q2-v1": {
		score: 2, max: 4, feedback: "方法步骤正确，最后一步计算失误",
		steps: []RubricStep{
			{Step: "移项：3x=12", Awarded: 2, Max: 2, Note: "等式变形正确"},
			{Step: "求 x", Awarded: 0, Max: 2, Note: "12÷3 误算为 3"},
		},
	},
	"sub-s04-q4-v1": {
		score: 3, max: 4, feedback: "方法全对，誊写数字顺序颠倒",
		steps: []RubricStep{
			{Step: "列式 (2×4)/(3×5)", Awarded: 3, Max: 3, Note: "草稿正确，结果为 8/15"},
			{Step: "誊写最终答案", Awarded: 0, Max: 1, Note: "提交写成 8/51，分母 15 颠倒为 51"},
		},
	},
}

var feedbackOverrides = map[string]string{
	"sub-s06-q1-v1": "首次提交，分子分母分别相加",
	"sub-s06-q1-v2": "订正版本：通分后 3/6+2/6=5/6",
	"sub-s02-q3-v1": "把第一次的 1/3 也当作 1/3 米",
	"sub-s03-q3-v1": "同一种解读",
	"sub-s04-q3-v1": "漏减第二次用去的长度",
	"sub-s05-q3-v1": "带分数形式，等于 11/3",
}
