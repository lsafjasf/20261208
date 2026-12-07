package hwdiag

import "sort"

func buildOverrides(l *Ledger) []TeacherOverride {
	out := []TeacherOverride{}
	for _, d := range l.Diagnoses {
		if d.CauseSource != "teacher_confirmed" || d.TeacherCause == nil ||
			d.TeacherCause.TargetType != "submission" || !d.Model.SupersededByTeacher {
			continue
		}
		tc := d.TeacherCause
		out = append(out, TeacherOverride{
			DiagnosisID: d.ID, StudentID: d.StudentID, StudentName: d.StudentName,
			GroupID: d.GroupID, QuestionID: d.QuestionID, SubmissionID: d.SubmissionID,
			ModelCause: d.Model.Cause, TeacherCause: tc.Cause,
			Teacher: tc.Teacher, TeacherCauseID: tc.ID, Note: tc.Note,
		})
	}
	return out
}

func buildRepresentatives(l *Ledger) []RepresentativeAnswer {
	subByID := map[string]Submission{}
	for _, s := range l.Submissions {
		subByID[s.ID] = s
	}
	out := []RepresentativeAnswer{}
	for _, d := range l.Diagnoses {
		if !d.Representative {
			continue
		}
		sub := subByID[d.SubmissionID]
		signal := ""
		if len(d.Model.Signals) > 0 {
			signal = d.Model.Signals[0]
		}
		source := "model"
		if d.CauseSource == "teacher_confirmed" {
			source = "teacher_confirmed"
		}
		out = append(out, RepresentativeAnswer{
			Cause: d.FinalCause, CauseLabel: causeLabels[d.FinalCause],
			DiagnosisID: d.ID, StudentID: d.StudentID, StudentName: d.StudentName,
			GroupID: d.GroupID, QuestionID: d.QuestionID, QuestionVersion: d.QuestionVersion,
			SubmissionID: d.SubmissionID, SubmissionVersion: d.SubmissionVersion,
			Answer: sub.Answer, GradingEvidenceID: d.GradingEvidenceID,
			ModelSignal: signal, Source: source,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri := map[string]int{"carelessness": 0, "concept_confusion": 1, "misread": 2}
		return ri[out[i].Cause] < ri[out[j].Cause]
	})
	return out
}

func buildConceptVsAmbiguity(l *Ledger) ConceptVsAmbiguity {
	conceptIndividual := 0
	for _, d := range l.Diagnoses {
		if d.Status == "active" && d.FinalCause == "concept_confusion" {
			conceptIndividual++
		}
	}
	conceptGroups, ambiguityGroups := []string{}, []string{}
	examples := []string{}
	for _, gd := range l.GroupDiagnoses {
		switch gd.Cause {
		case "group_concept_confusion":
			conceptGroups = append(conceptGroups, gd.ID)
		case "question_ambiguity", "question_ambiguity_risk":
			ambiguityGroups = append(ambiguityGroups, gd.ID)
			if len(gd.RepresentativeAnswers) > 0 {
				examples = append(examples, gd.GroupID+":"+gd.RepresentativeAnswers[0])
			}
		}
	}
	return ConceptVsAmbiguity{
		ConceptIndividualCount:   conceptIndividual,
		ConceptGroupDiagnoses:    conceptGroups,
		AmbiguityTeacherCauses:   []string{AmbTCID},
		AmbiguityRevisions:       []string{AmbRevID},
		AmbiguityGroupDiagnoses:  ambiguityGroups,
		AmbiguityClusterExamples: examples,
		Note:                     "概念混淆归属学生侧概念掌握（按提交作答模式判定）；题目歧义归属题目侧缺陷（教师确认+修订+群体重开）。两者使用不同原因码与不同诊断范围，互不覆盖。",
	}
}
