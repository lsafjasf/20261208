package hwdiag

import "fmt"

type engine struct {
	ledger       *Ledger
	students     map[string]Student
	teacherBySub map[string]*TeacherCause
}

func newEngine(l *Ledger) *engine {
	students := make(map[string]Student, len(l.Students))
	for _, st := range l.Students {
		students[st.ID] = st
	}
	return &engine{
		ledger:       l,
		students:     students,
		teacherBySub: teacherCauseByTarget(l.TeacherCauses),
	}
}

func (e *engine) gradingByID() map[string]GradingEvidence {
	m := make(map[string]GradingEvidence, len(e.ledger.GradingEvidence))
	for _, ge := range e.ledger.GradingEvidence {
		m[ge.ID] = ge
	}
	return m
}

func (e *engine) findSubmission(id string) Submission {
	for _, sub := range e.ledger.Submissions {
		if sub.ID == id {
			return sub
		}
	}
	return Submission{}
}

// buildSubmissionDiagnosis 生成一条提交级诊断。
// 教师确认错因是最高优先证据：最终分类以教师为准，模型结论原样保留留痕、不可覆盖。
func (e *engine) buildSubmissionDiagnosis(runID, diagID, status string, sub Submission,
	ge GradingEvidence, qv *QuestionVersion, replaces string) Diagnosis {

	verdict := classifySubmission(qv, sub, ge)
	diag := Diagnosis{
		ID: diagID, RunID: runID,
		StudentID: sub.StudentID, StudentName: e.students[sub.StudentID].Name,
		GroupID: sub.GroupID, QuestionID: sub.QuestionID,
		QuestionVersion: ge.QuestionVersion,
		SubmissionID:    sub.ID, SubmissionVersion: sub.Version,
		GradingEvidenceID: ge.ID,
		FinalCause:        verdict.cause, CauseSource: "model",
		Concept: verdict.concept,
		Model: ModelVerdict{
			Cause: verdict.cause, Confidence: verdict.confidence,
			Signals: verdict.signals, Basis: verdict.basis,
			RuleVersion: RuleVer, Concept: verdict.concept,
		},
		EvidenceSummary: append([]string(nil), verdict.signals...),
		Status:          status, Replaces: replaces, CreatedAt: RunTime,
	}

	if tc, ok := e.teacherBySub[sub.ID]; ok {
		if diag.Model.Cause != tc.Cause {
			diag.Model.SupersededByTeacher = true
		}
		diag.FinalCause = tc.Cause
		diag.CauseSource = "teacher_confirmed"
		diag.Concept = tc.Concept
		diag.TeacherCauseID = tc.ID
		cp := *tc
		diag.TeacherCause = &cp
		diag.EvidenceSummary = append(diag.EvidenceSummary,
			fmt.Sprintf("teacher:%s:%s", tc.Teacher, tc.Cause))
	}
	return diag
}
