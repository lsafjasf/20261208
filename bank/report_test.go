package bank

import (
	"encoding/json"
	"testing"
)

func TestReportSeparatesDeletionImpactAndOldReferences(t *testing.T) {
	merged, mergeReport := Merge(Bank{Questions: []Question{
		{ID: "q", Stem: "题目", Answer: "答案", KnowledgePoint: "知识点"},
	}})
	papers := []ExamPaper{{
		ID:        "paper",
		Title:     "旧试卷",
		Questions: []ExamReference{{QuestionID: "q", Position: 1}},
	}}
	deleted := DeleteQuestion(merged, "q", papers)
	report := Report{
		QuestionBank:      deleted.Bank,
		ExamPapers:        deleted.Papers,
		MergeReport:       &mergeReport,
		DeletionImpact:    &deleted.Impact,
		OldExamReferences: deleted.OldExamReferences,
	}

	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		t.Fatal(err)
	}
	if _, ok := top["deletionImpact"]; !ok {
		t.Fatal("deletionImpact is not a top-level JSON member")
	}
	if _, ok := top["oldExamReferences"]; !ok {
		t.Fatal("oldExamReferences is not a top-level JSON member")
	}
}
