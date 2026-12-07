package hwdiag

import "sort"

// runInitial 执行初始诊断：按提交版本与评分证据共同分类，
// 同一学生同一题的旧提交版本诊断被订正版本取代。
func (e *engine) runInitial() []Diagnosis {
	grading := e.gradingByID()
	diags := make([]Diagnosis, 0, len(e.ledger.Submissions))

	for _, sub := range e.ledger.Submissions {
		ge := grading["grade-"+sub.ID]
		q := findQuestion(e.ledger.Questions, sub.QuestionID)
		qv := findVersion(q, "v1")
		diagID := "diag-init-" + sub.ID
		diag := e.buildSubmissionDiagnosis("run-init", diagID, "active", sub, ge, qv, "")
		diags = append(diags, diag)
	}

	sort.SliceStable(diags, func(i, j int) bool {
		return diagLess(diags[i], diags[j])
	})
	return diags
}

func diagLess(a, b Diagnosis) bool {
	qi := map[string]int{}
	for i, q := range questionOrder {
		qi[q] = i
	}
	if a.QuestionID != b.QuestionID {
		return qi[a.QuestionID] < qi[b.QuestionID]
	}
	return a.ID < b.ID
}
