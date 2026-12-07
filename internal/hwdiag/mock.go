package hwdiag

const (
	RunTime  = "2026-12-08T08:30:00+08:00"
	RuleVer  = "classify-1.0"
	AmbQID   = "q-rope-amb"
	AmbRevID = "rev-qamb-v2"
	AmbTCID  = "tc-q-amb-v1"
)

func mockAssignment() Assignment {
	return Assignment{
		ID: "hw-fractions-20261208", Title: "七年级数学·分数与方程作业（2026-12-06）",
		Subject: "math", Date: "2026-12-06",
	}
}

func mockGroups() []Group {
	return []Group{
		{ID: "g71", Name: "七年级(1)班"},
		{ID: "g72", Name: "七年级(2)班"},
	}
}

func mockStudents() []Student {
	return []Student{
		{ID: "s01", Name: "林一鸣", GroupID: "g71"},
		{ID: "s02", Name: "陈雨桐", GroupID: "g71"},
		{ID: "s03", Name: "王浩然", GroupID: "g71"},
		{ID: "s04", Name: "李思颖", GroupID: "g71"},
		{ID: "s05", Name: "赵梓涵", GroupID: "g71"},
		{ID: "s06", Name: "刘子墨", GroupID: "g72"},
		{ID: "s07", Name: "孙佳怡", GroupID: "g72"},
		{ID: "s08", Name: "吴启航", GroupID: "g72"},
		{ID: "s09", Name: "郑晓峰", GroupID: "g72"},
		{ID: "s10", Name: "何雨欣", GroupID: "g72"},
	}
}

func mockQuestions() []Question {
	return []Question{
		{
			ID: "q-frac-add", Title: "分数加法 1/2 + 1/3", Subject: "math",
			Versions: []QuestionVersion{{
				Version: "v1", Stem: "计算：1/2 + 1/3（结果用最简分数表示）。",
				AnswerFormat: "fraction", Concept: "fraction_addition",
				CorrectAnswers: []string{"5/6", "10/12"},
				Patterns: []Pattern{
					{Match: "2/5", MatchKind: "rational", Cause: "concept_confusion",
						Concept: "fraction_addition", Signal: "distractor:add-numerator-denominator",
						Description: "分子与分母分别相加：(1+1)/(2+3)=2/5"},
					{Match: "1/6", MatchKind: "rational", Cause: "concept_confusion",
						Concept: "fraction_addition", Signal: "distractor:multiply-denominators",
						Description: "把加法误做成乘法：1/2 × 1/3 = 1/6"},
				},
			}},
		},
		{
			ID: "q-linear-eq", Title: "解方程 3x + 6 = 18", Subject: "math",
			Versions: []QuestionVersion{{
				Version: "v1", Stem: "解方程：3x + 6 = 18，写出 x 的值。",
				AnswerFormat: "numeric", Concept: "linear_equation",
				CorrectAnswers: []string{"4"},
				Patterns: []Pattern{
					{Match: "6", MatchKind: "rational", Cause: "concept_confusion",
						Concept: "linear_equation", Signal: "distractor:skip-constant",
						Description: "直接 18÷3=6，忽略先移项减去常数 6"},
					{Match: "12", MatchKind: "rational", Cause: "concept_confusion",
						Concept: "linear_equation", Signal: "distractor:forget-divide",
						Description: "算出 18−6=12 后忘记除以系数 3"},
				},
			}},
		},
	}
}
