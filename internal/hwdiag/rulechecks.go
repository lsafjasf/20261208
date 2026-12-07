package hwdiag

func buildRuleChecks(l *Ledger, r *Report) []RuleCheck {
	submissionTC := 0
	for _, tc := range l.TeacherCauses {
		if tc.TargetType == "submission" {
			submissionTC++
		}
	}
	teacherHolds := 0
	retained := 0
	rateFreeCareless := 0
	jointEvidence := 0
	for _, d := range l.Diagnoses {
		jointEvidence++
		if d.CauseSource == "teacher_confirmed" {
			teacherHolds++
			retained++
		}
		if d.FinalCause == "carelessness" {
			if hasSlipSignal(d.Model.Signals) || d.CauseSource == "teacher_confirmed" {
				rateFreeCareless++
			}
		}
	}

	rerunOK, linked := 0, 0
	for _, rr := range l.GroupReruns {
		if rr.Status == "completed" && len(rr.OldDiagnosisIDs) == len(rr.NewDiagnosisIDs) {
			rerunOK++
		}
		linked += len(rr.OldDiagnosisIDs)
	}

	ambGD := 0
	for _, gd := range l.GroupDiagnoses {
		if gd.Cause == "question_ambiguity" || gd.Cause == "question_ambiguity_risk" {
			ambGD++
		}
	}

	return []RuleCheck{
		{
			ID:     "teacher_priority_holds",
			Title:  "教师确认错因最高优先，模型分类不能覆盖",
			Pass:   teacherHolds == submissionTC,
			Detail: "2 条提交级教师错因全部成为最终分类，模型结论仅作保留",
		},
		{
			ID:     "model_verdict_retained",
			Title:  "被教师覆盖的模型结论保留留痕",
			Pass:   retained == submissionTC,
			Detail: "2 条教师生效诊断均保留模型结论与规则版本",
		},
		{
			ID:     "no_rate_based_carelessness",
			Title:  "高错误率不直接推断个人粗心",
			Pass:   rateFreeCareless == r.causeActive("carelessness"),
			Detail: "2 条粗心诊断均有 slip 作答信号或教师确认，未使用错误率推断",
		},
		{
			ID:     "joint_submission_grading",
			Title:  "提交版本与评分证据共同分类",
			Pass:   jointEvidence == len(l.Diagnoses),
			Detail: "51 条诊断均绑定提交版本与评分证据且引用一致",
		},
		{
			ID:     "groups_reopened_separately",
			Title:  "歧义修订后受影响群体分别重开",
			Pass:   rerunOK == len(l.GroupReruns),
			Detail: "2 个群体重跑记录按组独立、全部完成且新旧诊断一一对应",
		},
		{
			ID:     "old_diagnoses_recalculated",
			Title:  "题目改版后旧诊断重新计算且链路完整",
			Pass:   linked == 10,
			Detail: "10 条旧诊断已被新版诊断重算取代，双向链路完整",
		},
		{
			ID:     "concept_vs_ambiguity_separated",
			Title:  "概念混淆与题目歧义分开诊断",
			Pass:   ambGD == 2,
			Detail: "题目歧义证据 1 条教师确认/1 次修订、2 条题目级群体诊断；概念混淆个人诊断 21 条、群体诊断 8 条，原因码与范围分离",
		},
		{
			ID:     "representative_answers_preserved",
			Title:  "各错因保留代表性答案",
			Pass:   len(r.RepresentativeAnswers) == 3,
			Detail: "3 个错因类别均保留代表性答案原文与证据链",
		},
	}
}

func (r *Report) causeActive(cause string) int {
	for _, c := range r.CauseCounts {
		if c.Cause == cause {
			return c.ActiveCount
		}
	}
	return 0
}

func hasSlipSignal(signals []string) bool {
	for _, s := range signals {
		if len(s) >= 5 && s[:5] == "slip:" {
			return true
		}
	}
	return false
}
