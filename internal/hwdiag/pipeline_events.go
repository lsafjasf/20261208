package hwdiag

import (
	"fmt"
	"sort"
)

// emitTeacherEvents 按教师确认顺序写入事件：
// 先记录高优先证据本身，再记录其如何覆盖模型分类（模型结论保留留痕）。
func emitTeacherEvents(l *Ledger) {
	diagBySub := map[string]Diagnosis{}
	for _, d := range l.Diagnoses {
		diagBySub[d.SubmissionID] = d
	}
	for _, tc := range l.TeacherCauses {
		if tc.TargetType != "submission" {
			l.addEvent("teacher_cause_added",
				fmt.Sprintf("教师 %s 确认 question 目标 %s 的错因=%s（高优先证据）",
					tc.Teacher, tc.TargetID, tc.Cause),
				tc.ID)
			for _, gd := range l.GroupDiagnoses {
				if gd.QuestionID == tc.QuestionID && gd.QuestionVersion == tc.QuestionVersion {
					l.addEvent("teacher_priority_applied",
						fmt.Sprintf("群体诊断 %s 题目级错因以教师确认为准：模型=question_ambiguity_risk → 教师=%s",
							gd.ID, tc.Cause),
						gd.ID)
				}
			}
			continue
		}
		d := diagBySub[tc.TargetID]
		l.addEvent("teacher_cause_added",
			fmt.Sprintf("教师 %s 确认 submission 目标 %s 的错因=%s（高优先证据）",
				tc.Teacher, tc.TargetID, tc.Cause),
			tc.ID)
		l.addEvent("teacher_priority_applied",
			fmt.Sprintf("诊断 %s 最终错因以教师确认为准：模型=%s → 教师=%s（模型结论保留，不可覆盖）",
				d.ID, d.Model.Cause, tc.Cause),
			d.ID)
	}
}

// markRepresentatives 为每个学生侧错因类别保留一条代表性答案。
// 正确作答与题目歧义不占用学生错因代表名额。
func markRepresentatives(l *Ledger) {
	want := map[string]bool{
		"carelessness": true, "concept_confusion": true, "misread": true,
	}
	chosen := map[string]string{}
	order := make([]int, len(l.Diagnoses))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		da, db := l.Diagnoses[order[a]], l.Diagnoses[order[b]]
		if da.FinalCause != db.FinalCause {
			return da.FinalCause < db.FinalCause
		}
		if da.FinalCause == "carelessness" && da.CauseSource != db.CauseSource {
			return da.CauseSource == "teacher_confirmed"
		}
		return diagLess(da, db)
	})
	for _, idx := range order {
		d := &l.Diagnoses[idx]
		if d.Status != "active" || !want[d.FinalCause] {
			continue
		}
		if _, ok := chosen[d.FinalCause]; ok {
			continue
		}
		d.Representative = true
		chosen[d.FinalCause] = d.ID
	}
}
