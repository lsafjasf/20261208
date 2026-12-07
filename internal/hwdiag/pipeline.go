package hwdiag

import (
	"fmt"
	"sort"
)

func BuildLedger() *Ledger {
	students := mockStudents()
	questions := allMockQuestions()
	subs := buildSubmissions(students)
	grading := gradeSubmissions(questions, subs)

	l := &Ledger{
		Format: "hwdiag-ledger/1", Module: "hwdiag",
		CreatedAt: RunTime, UpdatedAt: RunTime,
		Assignment:       mockAssignment(),
		Groups:           mockGroups(),
		Students:         students,
		Questions:        questions,
		Submissions:      subs,
		GradingEvidence:  grading,
		TeacherCauses:    mockTeacherCauses(),
		QuestionRevision: []QuestionRevision{mockRevision()},
		Events:           []Event{},
	}
	en := newEngine(l)

	l.addEvent("mock_seeded",
		fmt.Sprintf("本地 mock 载入确定性错误作答矩阵：%d 个群体、%d 名学生、%d 道题、%d 个提交版本与评分证据",
			len(l.Groups), len(l.Students), len(l.Questions), len(l.Submissions)),
		"mock")

	l.Diagnoses = en.runInitial()
	markReplaced(l)
	for _, ev := range replacementEvents(l) {
		l.Events = append(l.Events, ev)
	}

	l.GroupDiagnoses = en.buildInitialGroupDiagnoses()
	l.DiagnosisRuns = append(l.DiagnosisRuns, DiagnosisRun{
		ID: "run-init", Kind: "initial",
		DiagnosisIDs: initialRunIDs(l), Status: "completed",
		StartedAt: RunTime, CompletedAt: RunTime,
	})
	l.addEvent("diagnosis_run",
		fmt.Sprintf("初始诊断完成：%d 条提交级诊断、%d 条群体诊断",
			countRun(l, "run-init"), len(l.GroupDiagnoses)),
		"run-init")

	en.applyTeacherQuestionCause()
	emitTeacherEvents(l)

	rev := l.QuestionRevision[0]
	l.addEvent("question_revised",
		fmt.Sprintf("题目 %s 从 %s 修订到 %s（原因=%s）：%s",
			rev.QuestionID, rev.FromVersion, rev.ToVersion, rev.Reason, rev.Clarification),
		rev.ID)

	newGrading, newDiags, newGroupDiags, reruns := en.applyRevision()
	l.GradingEvidence = append(l.GradingEvidence, newGrading...)
	l.Diagnoses = append(l.Diagnoses, newDiags...)
	l.GroupDiagnoses = append(l.GroupDiagnoses, newGroupDiags...)
	l.GroupReruns = reruns

	rerunIDs := make([]string, 0, len(reruns))
	for _, r := range reruns {
		rerunIDs = append(rerunIDs, r.ID)
	}
	l.DiagnosisRuns = append(l.DiagnosisRuns, DiagnosisRun{
		ID: "run-" + rev.ID, Kind: "revision_rerun",
		QuestionID: rev.QuestionID, RevisionID: rev.ID,
		GroupIDs: groupIDs(reruns), DiagnosisIDs: diagIDs(newDiags),
		Status: "completed", StartedAt: RunTime, CompletedAt: RunTime,
	})

	for _, r := range reruns {
		l.addEvent("group_rerun_completed",
			fmt.Sprintf("群体 %s 诊断分别重开完成：%d 条旧诊断重算为 %d 条新诊断（rerun=%s）",
				r.GroupID, len(r.OldDiagnosisIDs), len(r.NewDiagnosisIDs), r.ID),
			r.ID)
	}
	l.addEvent("diagnosis_rerun_completed",
		fmt.Sprintf("修订 %s 触发 %d 个受影响群体分别重跑", rev.ID, 0), rev.ID)

	markRepresentatives(l)
	l.EventSeq = len(l.Events)
	return l
}

func (l *Ledger) addEvent(typ, message, ref string) {
	l.Events = append(l.Events, Event{
		Seq: len(l.Events) + 1, At: RunTime, Type: typ, Message: message, RefID: ref,
	})
}

func countRun(l *Ledger, run string) int {
	n := 0
	for _, d := range l.Diagnoses {
		if d.RunID == run {
			n++
		}
	}
	return n
}

func initialRunIDs(l *Ledger) []string {
	out := []string{}
	for _, d := range l.Diagnoses {
		if d.RunID == "run-init" {
			out = append(out, d.ID)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		var di, dj Diagnosis
		for _, d := range l.Diagnoses {
			if d.ID == out[i] {
				di = d
			}
			if d.ID == out[j] {
				dj = d
			}
		}
		return diagLess(di, dj)
	})
	for _, gd := range l.GroupDiagnoses {
		out = append(out, gd.ID)
	}
	return out
}

func diagIDs(ds []Diagnosis) []string {
	out := make([]string, 0, len(ds))
	for _, d := range ds {
		out = append(out, d.ID)
	}
	return out
}

func groupIDs(reruns []GroupRerun) []string {
	out := make([]string, 0, len(reruns))
	for _, r := range reruns {
		out = append(out, r.GroupID)
	}
	return out
}

func markReplaced(l *Ledger) {
	byKey := map[string]*Diagnosis{}
	for i := range l.Diagnoses {
		d := &l.Diagnoses[i]
		if d.RunID != "run-init" {
			continue
		}
		key := d.StudentID + "|" + d.QuestionID
		if cur, ok := byKey[key]; ok {
			if d.SubmissionVersion > cur.SubmissionVersion {
				cur.Status = "superseded"
				cur.SupersedeReason = "new_submission_version"
				cur.SupersededBy = d.ID
				byKey[key] = d
			}
		} else {
			byKey[key] = d
		}
	}
}

func replacementEvents(l *Ledger) []Event {
	type pair struct{ old, new string }
	pairs := []pair{}
	for _, d := range l.Diagnoses {
		if d.SupersedeReason == "new_submission_version" {
			pairs = append(pairs, pair{d.ID, d.SupersededBy})
		}
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].old < pairs[j].old })
	events := []Event{}
	for _, p := range pairs {
		events = append(events, Event{
			Seq: len(l.Events) + len(events) + 1, At: RunTime,
			Type:    "diagnosis_superseded",
			Message: fmt.Sprintf("学生 s06 题目 q-frac-add 的旧提交版本诊断 %s 被新版本诊断 %s 取代", p.old, p.new),
			RefID:   p.old,
		})
	}
	return events
}
