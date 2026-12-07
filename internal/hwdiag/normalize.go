package hwdiag

import "strings"

// normalizeAnswer 模拟本地 mock 的归一化：去掉“x=”等变量前缀，
// 分数与带分数保留原始可比较文本（答案键本身覆盖带分数写法）。
func normalizeAnswer(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "x=")
	s = strings.TrimPrefix(s, "X=")
	return strings.TrimSpace(s)
}

func questionShortID(questionID string) string {
	switch questionID {
	case "q-frac-add":
		return "q1"
	case "q-linear-eq":
		return "q2"
	case "q-rope-amb":
		return "q3"
	case "q-frac-mul":
		return "q4"
	}
	return questionID
}

func buildSubmissions(students []Student) []Submission {
	out := make([]Submission, 0, 41)
	for _, qid := range questionOrder {
		for _, sid := range studentOrder {
			cell := answerMatrix[qid][sid]
			out = append(out, Submission{
				ID:          "sub-" + sid + "-" + questionShortID(qid) + "-v1",
				StudentID:   sid,
				GroupID:     groupOf(students, sid),
				QuestionID:  qid,
				Version:     "v1",
				Attempt:     1,
				Answer:      cell.answer,
				Normalized:  normalizeAnswer(cell.answer),
				SubmittedAt: cell.at,
			})
			if qid == "q-frac-add" && sid == "s06" {
				out = append(out, Submission{
					ID:          "sub-s06-q1-v2",
					StudentID:   "s06",
					GroupID:     groupOf(students, "s06"),
					QuestionID:  "q-frac-add",
					Version:     "v2",
					Attempt:     2,
					Answer:      retrySubmission.answer,
					Normalized:  normalizeAnswer(retrySubmission.answer),
					SubmittedAt: retrySubmission.at,
				})
			}
		}
	}
	return out
}

func groupOf(students []Student, studentID string) string {
	for _, st := range students {
		if st.ID == studentID {
			return st.GroupID
		}
	}
	return ""
}
