package bank

import "testing"

func TestDeleteQuestionKeepsHistoricalPaperReferences(t *testing.T) {
	original := Bank{Questions: []Question{
		{ID: "q-1", Stem: "题目一", Answer: "甲", KnowledgePoint: "知识点一"},
		{ID: "q-2", Stem: "题目二", Answer: "乙", KnowledgePoint: "知识点二"},
	}}
	papers := []ExamPaper{{
		ID:    "paper-1",
		Title: "历史试卷",
		Questions: []ExamReference{
			{QuestionID: "q-1", Position: 1, Points: 10},
			{QuestionID: "q-2", Position: 2, Points: 20},
		},
	}}

	result := DeleteQuestion(original, "q-1", papers)

	if len(result.Bank.Questions) != 1 || result.Bank.Questions[0].ID != "q-2" {
		t.Fatalf("active bank = %v", questionIDs(result.Bank))
	}
	if len(original.Questions) != 2 || original.Questions[0].ID != "q-1" {
		t.Fatalf("input bank was mutated: %v", questionIDs(original))
	}
	if len(result.Papers[0].Questions) != 2 ||
		result.Papers[0].Questions[0].QuestionID != "q-1" {
		t.Fatal("historical paper reference was removed or rewritten")
	}
	if !result.Impact.RemovedFromBank ||
		result.Impact.BankCountBefore != 2 ||
		result.Impact.BankCountAfter != 1 {
		t.Fatalf("impact = %+v", result.Impact)
	}
	if result.Impact.QuestionSnapshot == nil || result.Impact.QuestionSnapshot.ID != "q-1" {
		t.Fatal("deleted question snapshot missing")
	}
	if len(result.Impact.AffectedPaperIDs) != 1 || result.Impact.AffectedPaperIDs[0] != "paper-1" {
		t.Fatalf("affected papers = %v", result.Impact.AffectedPaperIDs)
	}
	if len(result.Impact.RecheckedPapers) != 1 {
		t.Fatalf("rechecked papers = %+v", result.Impact.RecheckedPapers)
	}
	check := result.Impact.RecheckedPapers[0]
	if check.Status != "needs-revision" ||
		len(check.MissingQuestionIDs) != 1 ||
		check.MissingQuestionIDs[0] != "q-1" {
		t.Fatalf("paper check = %+v", check)
	}
	if len(result.OldExamReferences) != 1 {
		t.Fatalf("old references = %+v", result.OldExamReferences)
	}
	ref := result.OldExamReferences[0]
	if !ref.Preserved || !ref.QuestionGone || ref.Position != 1 {
		t.Fatalf("old reference = %+v", ref)
	}
}

func TestDeleteMergedQuestionCoversAliases(t *testing.T) {
	merged, _ := Merge(Bank{Questions: []Question{
		{ID: "canonical", Stem: "同一道题", Answer: "甲", KnowledgePoint: "知识点"},
		{ID: "alias", Stem: "同一道题?", Answer: "甲", KnowledgePoint: "知识点"},
	}})
	papers := []ExamPaper{{
		ID:    "paper",
		Title: "试卷",
		Questions: []ExamReference{
			{QuestionID: "canonical", Position: 1},
			{QuestionID: "alias", Position: 2},
		},
	}}

	result := DeleteQuestion(merged, "alias", papers)

	if len(result.Bank.Questions) != 0 {
		t.Fatalf("merged question still active: %v", questionIDs(result.Bank))
	}
	if len(result.Papers[0].Questions) != 2 {
		t.Fatal("paper history was altered")
	}
	if len(result.OldExamReferences) != 2 {
		t.Fatalf("old references = %+v", result.OldExamReferences)
	}
	check := result.Impact.RecheckedPapers[0]
	if len(check.MissingQuestionIDs) != 2 {
		t.Fatalf("missing IDs = %v, want canonical and alias", check.MissingQuestionIDs)
	}
}

func TestWithoutDeleteMergedAliasStillResolves(t *testing.T) {
	merged, _ := Merge(Bank{Questions: []Question{
		{ID: "canonical", Stem: "同一道题", Answer: "甲", KnowledgePoint: "知识点"},
		{ID: "alias", Stem: "同一道题?", Answer: "甲", KnowledgePoint: "知识点"},
	}})
	papers := []ExamPaper{{
		ID:        "paper",
		Title:     "试卷",
		Questions: []ExamReference{{QuestionID: "alias", Position: 1}},
	}}

	checks := RecheckPapers(papers, merged)
	if checks[0].Status != "ok" {
		t.Fatalf("merged alias should still resolve: %+v", checks[0])
	}
}

func TestDeleteMissingQuestionReportsOrphanReference(t *testing.T) {
	papers := []ExamPaper{{
		ID:        "paper",
		Title:     "试卷",
		Questions: []ExamReference{{QuestionID: "gone", Position: 1}},
	}}

	result := DeleteQuestion(Bank{}, "gone", papers)
	if result.Impact.RemovedFromBank {
		t.Fatal("missing question reported as removed")
	}
	if result.Impact.QuestionSnapshot != nil {
		t.Fatal("missing question should not have a snapshot")
	}
	if len(result.OldExamReferences) != 1 || !result.OldExamReferences[0].Preserved {
		t.Fatalf("old references = %+v", result.OldExamReferences)
	}
	if result.Impact.RecheckedPapers[0].Status != "needs-revision" {
		t.Fatalf("check = %+v", result.Impact.RecheckedPapers[0])
	}
}
