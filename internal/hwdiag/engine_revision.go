package hwdiag

import "fmt"

// applyTeacherQuestionCause 把题目级教师错因应用到对应群体诊断：
// 歧义风险升级为已确认题目歧义，教师证据优先于模型风险标记。
func (e *engine) applyTeacherQuestionCause() {
	var tc *TeacherCause
	for i := range e.ledger.TeacherCauses {
		if e.ledger.TeacherCauses[i].ID == AmbTCID {
			tc = &e.ledger.TeacherCauses[i]
		}
	}
	for i := range e.ledger.GroupDiagnoses {
		gd := &e.ledger.GroupDiagnoses[i]
		if gd.QuestionID != AmbQID || gd.QuestionVersion != "v1" {
			continue
		}
		gd.History = append(gd.History, GroupHistoryEntry{
			At: RunTime, From: "open/question_ambiguity_risk",
			To:     "confirmed/question_ambiguity",
			Reason: "teacher_confirmed_question_cause", RefID: tc.ID,
		})
		gd.Cause = tc.Cause
		gd.Status = "confirmed"
		gd.TeacherCauseID = tc.ID
	}
}

// applyRevision 执行题目改版：按新版本答案键对保留的旧提交版本重新评分，
// 旧诊断标记被取代，并为每个受影响群体分别重开诊断。
func (e *engine) applyRevision() ([]GradingEvidence, []Diagnosis, []GroupDiagnosis, []GroupRerun) {
	rev := e.ledger.QuestionRevision[0]
	q := findQuestion(e.ledger.Questions, rev.QuestionID)
	v2 := findVersion(q, rev.ToVersion)

	newGrading := []GradingEvidence{}
	newDiags := []Diagnosis{}
	newGroupDiags := []GroupDiagnosis{}
	reruns := []GroupRerun{}

	for _, group := range e.ledger.Groups {
		rerun := GroupRerun{
			ID:      fmt.Sprintf("gr-%s-%s", rev.ID, group.ID),
			BatchID: rev.ID, QuestionID: rev.QuestionID, RevisionID: rev.ID,
			FromVersion: rev.FromVersion, ToVersion: rev.ToVersion,
			GroupID: group.ID, Status: "completed",
			ReopenedAt: RunTime, CompletedAt: RunTime,
			Note: fmt.Sprintf("题目 %s 修订 %s 后，群体 %s 的诊断单独重开并按 %s 重新计算",
				rev.QuestionID, rev.ID, group.ID, rev.ToVersion),
			OldGroupDiagnosisID: fmt.Sprintf("gd-%s-%s-v1", group.ID, rev.QuestionID),
			NewGroupDiagnosisID: fmt.Sprintf("gd-%s-%s-v2", group.ID, rev.QuestionID),
		}

		for _, sub := range e.ledger.Submissions {
			if sub.QuestionID != rev.QuestionID || sub.GroupID != group.ID {
				continue
			}
			oldDiagID := "diag-init-" + sub.ID
			newGradeID := fmt.Sprintf("grade-%s-%s", rev.ID, sub.ID)
			newDiagID := fmt.Sprintf("diag-%s-%s", rev.ID, sub.ID)

			ok, _ := answerKeyMatch(v2, sub.Normalized)
			ge := GradingEvidence{
				ID: newGradeID, SubmissionID: sub.ID,
				QuestionID: rev.QuestionID, QuestionVersion: rev.ToVersion,
				Grader: "auto-regrade", Correct: ok, MaxScore: 1,
				Feedback: "题目改版后按 v2 答案键对保留的提交版本 v1 重新评分",
				GradedAt: RunTime,
			}
			if ok {
				ge.Score, ge.MatchedKey = 1, v2.CorrectAnswers[0]
			}
			newGrading = append(newGrading, ge)

			diag := e.buildSubmissionDiagnosis("run-"+rev.ID, newDiagID, "active", sub, ge, v2, oldDiagID)
			newDiags = append(newDiags, diag)

			rerun.AffectedSubmissionID = append(rerun.AffectedSubmissionID, sub.ID)
			rerun.OldDiagnosisIDs = append(rerun.OldDiagnosisIDs, oldDiagID)
			rerun.NewDiagnosisIDs = append(rerun.NewDiagnosisIDs, newDiagID)
		}

		oldGD := e.findGroupDiag(rerun.OldGroupDiagnosisID)
		oldGD.Status = "superseded"
		oldGD.SupersededBy = rerun.NewGroupDiagnosisID

		for _, oldDiagID := range rerun.OldDiagnosisIDs {
			if d := e.findDiagnosis(oldDiagID); d != nil {
				d.Status = "superseded"
				d.SupersedeReason = "question_revision:" + rev.ID
				d.SupersededBy = "diag-" + rev.ID + "-" + d.SubmissionID
			}
		}
		newGD := e.recalculateGroupDiag(oldGD, rev, rerun, v2, newDiags)
		newGroupDiags = append(newGroupDiags, newGD)
		reruns = append(reruns, rerun)
	}
	return newGrading, newDiags, newGroupDiags, reruns
}

func (e *engine) findDiagnosis(id string) *Diagnosis {
	for i := range e.ledger.Diagnoses {
		if e.ledger.Diagnoses[i].ID == id {
			return &e.ledger.Diagnoses[i]
		}
	}
	return nil
}

func (e *engine) findGroupDiag(id string) *GroupDiagnosis {
	for i := range e.ledger.GroupDiagnoses {
		if e.ledger.GroupDiagnoses[i].ID == id {
			return &e.ledger.GroupDiagnoses[i]
		}
	}
	return nil
}

func (e *engine) recalculateGroupDiag(old *GroupDiagnosis, rev QuestionRevision,
	rerun GroupRerun, v2 *QuestionVersion, fresh []Diagnosis) GroupDiagnosis {
	cells := []groupCell{}
	for _, d := range fresh {
		if d.GroupID != rerun.GroupID {
			continue
		}
		sub := e.findSubmission(d.SubmissionID)
		cells = append(cells, groupCell{sub: sub, ge: GradingEvidence{Correct: d.FinalCause == "correct"}})
	}
	clusters := e.buildClusters(cells, v2)
	conceptHits := countPatternHits(clusters, "concept_confusion")
	ngd := GroupDiagnosis{
		ID: rerun.NewGroupDiagnosisID, GroupID: old.GroupID,
		QuestionID: old.QuestionID, QuestionVersion: rev.ToVersion,
		Cause: "group_concept_confusion", Status: "recalculated",
		ErrorRate: old.ErrorRate, GradedCount: old.GradedCount, WrongCount: old.WrongCount,
		Clusters: clusters,
		Signals:  []string{"cataloged-misconception-cluster"},
		Basis: fmt.Sprintf("群体错误率 %s；有 %d 份作答命中概念混淆模式，属共性概念缺口（教学侧），与题目歧义分开处理。",
			pct(old.ErrorRate), conceptHits),
		RevisionID: rev.ID, RerunID: rerun.ID, Replaces: old.ID,
		RepresentativeAnswers: conceptRepr(append([]Cluster(nil), clusters...)),
		History: []GroupHistoryEntry{{
			At: RunTime, From: "question_ambiguity/confirmed",
			To:     "recalculated/group_concept_confusion",
			Reason: "revision_rerun:" + rev.ID, RefID: rerun.ID,
		}},
		CreatedAt: RunTime, UpdatedAt: RunTime,
	}
	return ngd
}
