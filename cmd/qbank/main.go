package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	"questionbank/bank"
	"questionbank/mock"
)

func main() {
	outPath := flag.String("out", "report.json", "path of the JSON report")
	deleteID := flag.String("delete", "", "question ID to remove from the active bank")
	flag.Parse()

	demo := mock.BuildDemo()
	merged, mergeReport := bank.Merge(demo.Banks...)

	target := *deleteID
	if target == "" {
		target = demo.DeleteQuestionID
	}
	deleted := bank.DeleteQuestion(merged, target, demo.Papers)

	report := bank.Report{
		QuestionBank:      deleted.Bank,
		ExamPapers:        deleted.Papers,
		MergeReport:       &mergeReport,
		DeletionImpact:    &deleted.Impact,
		OldExamReferences: deleted.OldExamReferences,
	}
	if err := writeReport(*outPath, report); err != nil {
		log.Fatalf("write report: %v", err)
	}

	fmt.Printf(
		"merged %d -> %d questions; deleted %s; affected papers: %d; wrote %s\n",
		mergeReport.InputQuestions,
		mergeReport.OutputQuestions,
		target,
		len(deleted.Impact.AffectedPaperIDs),
		*outPath,
	)
}

func writeReport(path string, report bank.Report) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(report)
}
