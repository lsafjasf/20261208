package hwdiag

func mockTeacherCauses() []TeacherCause {
	return []TeacherCause{
		{
			ID: "tc-s03-q2", TargetType: "submission", TargetID: "sub-s03-q2-v1",
			QuestionID: "q-linear-eq", QuestionVersion: "v1",
			Cause: "concept_confusion", Concept: "linear_equation", Teacher: "t-wang",
			Note:        "查看学生草稿：移项得到 3x=12 完全正确，但学生坚持 12÷3=3，属于等式性质与除法意义的概念混淆，不是偶发笔误；模型按最后一步判为粗心，教师确认以概念混淆为准。",
			ConfirmedAt: "2026-12-07T14:30:00+08:00", Priority: "teacher_confirmed",
		},
		{
			ID: "tc-s04-q4", TargetType: "submission", TargetID: "sub-s04-q4-v1",
			QuestionID: "q-frac-mul", QuestionVersion: "v1",
			Cause: "carelessness", Concept: "fraction_multiplication", Teacher: "t-li",
			Note:        "草稿纸上列式与结果 8/15 均正确，提交时把分母 15 誊写成 51，数字顺序颠倒，确认誊写粗心。",
			ConfirmedAt: "2026-12-07T15:05:00+08:00", Priority: "teacher_confirmed",
		},
		{
			ID: AmbTCID, TargetType: "question", TargetID: AmbQID,
			QuestionID: AmbQID, QuestionVersion: "v1",
			Cause: "question_ambiguity", Teacher: "t-wang",
			Note:        "题干“第一次用去 1/3”未说明是全长的 1/3（分率）还是 1/3 米（具体量），与第二次的“1/3 米”并列产生两种合理解读：11/3 米与 16/3 米都有多名学生作答支撑。这是题目歧义，不是某个学生粗心；建议修订题干后对受影响班级分别重开诊断。",
			ConfirmedAt: "2026-12-07T15:20:00+08:00", Priority: "teacher_confirmed",
		},
	}
}

func mockRevision() QuestionRevision {
	return QuestionRevision{
		ID: AmbRevID, QuestionID: AmbQID,
		FromVersion: "v1", ToVersion: "v2", Reason: "ambiguity",
		Clarification:     "把“第一次用去 1/3”明确为“第一次用去全长的 1/3”，消除裸分数表示分率还是具体长度的歧义；修订后唯一答案为 11/3 米（即 3又2/3 米）。",
		ChangedFields:     []string{"stem", "patterns", "note"},
		NewCorrectAnswers: []string{"11/3", "3又2/3"},
		CreatedBy:         "t-wang",
		TeacherCauseID:    AmbTCID,
		CreatedAt:         "2026-12-07T16:05:00+08:00",
	}
}

func teacherCauseByTarget(causes []TeacherCause) map[string]*TeacherCause {
	m := make(map[string]*TeacherCause, len(causes))
	for i := range causes {
		if causes[i].TargetType == "submission" {
			m[causes[i].TargetID] = &causes[i]
		}
	}
	return m
}
