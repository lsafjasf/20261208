package hwdiag

func mockRopeQuestion() Question {
	note := "裸分数 1/3 未注明是“全长的 1/3”还是“1/3 米”，存在两种合理解读。"
	return Question{
		ID: "q-rope-amb", Title: "绳子用去问题（歧义题）", Subject: "math",
		Versions: []QuestionVersion{
			{
				Version:        "v1",
				Stem:           "一根绳子长 6 米。第一次用去 1/3，第二次用去 1/3 米。还剩多少米？",
				AnswerFormat:   "fraction",
				Concept:        "fraction_rate_vs_quantity",
				CorrectAnswers: []string{"11/3", "3又2/3"},
				Patterns: []Pattern{
					{Match: "4", MatchKind: "rational", Cause: "misread",
						Concept: "condition_omission", Signal: "distractor:omit-second-use",
						Description: "只算 6×(1−1/3)=4，漏减第二次用去的 1/3 米"},
				},
				Note: note,
			},
			{
				Version:        "v2",
				Stem:           "一根绳子长 6 米。第一次用去全长的 1/3，第二次用去 1/3 米。还剩多少米？",
				AnswerFormat:   "fraction",
				Concept:        "fraction_rate_vs_quantity",
				CorrectAnswers: []string{"11/3", "3又2/3"},
				Patterns: []Pattern{
					{Match: "16/3", MatchKind: "rational", Cause: "concept_confusion",
						Concept:     "fraction_rate_vs_quantity",
						Signal:      "distractor:treat-rate-as-fixed-length",
						Description: "题干已明确“全长的 1/3”，仍按 1/3 米计算：6−1/3−1/3=16/3，属分率与具体量混淆"},
					{Match: "4", MatchKind: "rational", Cause: "misread",
						Concept: "condition_omission", Signal: "distractor:omit-second-use",
						Description: "只算 6×(1−1/3)=4，漏减第二次用去的 1/3 米"},
				},
				Note: note,
			},
		},
	}
}

func mockFracMulQuestion() Question {
	return Question{
		ID: "q-frac-mul", Title: "分数乘法 2/3 × 4/5", Subject: "math",
		Versions: []QuestionVersion{{
			Version: "v1", Stem: "计算：2/3 × 4/5（结果用最简分数表示）。",
			AnswerFormat: "fraction", Concept: "fraction_multiplication",
			CorrectAnswers: []string{"8/15"},
			Patterns: []Pattern{
				{Match: "6/15", MatchKind: "rational", Cause: "concept_confusion",
					Concept:     "fraction_multiplication",
					Signal:      "distractor:add-nums-multiply-dens",
					Description: "分子相加 2+4=6、分母相乘 3×5=15，加法与乘法混用"},
				{Match: "8/5", MatchKind: "rational", Cause: "concept_confusion",
					Concept:     "fraction_multiplication",
					Signal:      "distractor:drop-denominator-factor",
					Description: "分子相乘得 8，分母只保留 5，漏乘分母 3"},
			},
		}},
	}
}

func allMockQuestions() []Question {
	qs := mockQuestions()
	qs = append(qs, mockRopeQuestion())
	qs = append(qs, mockFracMulQuestion())
	return qs
}
