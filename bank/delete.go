package bank

import "fmt"

type DeleteResult struct {
	Bank              Bank
	Papers            []ExamPaper
	Impact            DeletionImpact
	OldExamReferences []OldExamReference
}

// DeleteQuestion removes a question from the active bank only. ExamPaper values
// are returned untouched; affected papers are rechecked and reported separately.
func DeleteQuestion(bank Bank, questionID string, papers []ExamPaper) DeleteResult {
	beforeCount := len(bank.Questions)
	removed, aliases, found := removeQuestion(&bank, questionID)

	identifiers := make(map[string]bool)
	if found {
		identifiers[removed.ID] = true
		for _, id := range removed.SourceIDs {
			identifiers[id] = true
		}
	} else {
		identifiers[questionID] = true
	}
	for id := range aliases {
		identifiers[id] = true
	}

	checks := RecheckPapers(papers, bank)
	affected := make(map[string]bool)
	oldRefs := make([]OldExamReference, 0)
	for _, paper := range papers {
		for _, ref := range paper.Questions {
			if !identifiers[ref.QuestionID] {
				continue
			}
			affected[paper.ID] = true
			oldRefs = append(oldRefs, OldExamReference{
				PaperID:      paper.ID,
				PaperTitle:   paper.Title,
				QuestionID:   ref.QuestionID,
				Position:     ref.Position,
				Preserved:    true,
				QuestionGone: true,
			})
		}
	}

	impact := DeletionImpact{
		QuestionID:       questionID,
		RemovedFromBank:  found,
		BankCountBefore:  beforeCount,
		BankCountAfter:   len(bank.Questions),
		AffectedPaperIDs: sortedStrings(mapKeys(affected)),
		RecheckedPapers:  make([]PaperCheck, 0),
	}
	if found {
		snapshot := cloneQuestion(removed)
		impact.QuestionSnapshot = &snapshot
	}
	for _, check := range checks {
		if affected[check.PaperID] {
			impact.RecheckedPapers = append(impact.RecheckedPapers, check)
		}
	}

	return DeleteResult{
		Bank:              bank,
		Papers:            papers,
		Impact:            impact,
		OldExamReferences: oldRefs,
	}
}

func removeQuestion(bank *Bank, questionID string) (Question, map[string]bool, bool) {
	for i, q := range bank.Questions {
		if !questionMatchesID(q, questionID) {
			continue
		}
		aliases := make(map[string]bool)
		aliases[q.ID] = true
		for _, id := range q.SourceIDs {
			aliases[id] = true
		}
		remaining := make([]Question, 0, len(bank.Questions)-1)
		remaining = append(remaining, bank.Questions[:i]...)
		remaining = append(remaining, bank.Questions[i+1:]...)
		bank.Questions = remaining
		return q, aliases, true
	}
	return Question{}, nil, false
}

func questionMatchesID(q Question, questionID string) bool {
	if q.ID == questionID {
		return true
	}
	for _, sourceID := range q.SourceIDs {
		if sourceID == questionID {
			return true
		}
	}
	return false
}

// RecheckPapers verifies every historical reference against the active bank.
// Missing references are reported but never removed or rewritten.
func RecheckPapers(papers []ExamPaper, bank Bank) []PaperCheck {
	active := make(map[string]bool)
	for _, q := range bank.Questions {
		active[q.ID] = true
		for _, sourceID := range q.SourceIDs {
			active[sourceID] = true
		}
	}

	checks := make([]PaperCheck, 0, len(papers))
	for _, paper := range papers {
		missing := make([]string, 0)
		missingSeen := make(map[string]bool)
		for _, ref := range paper.Questions {
			if active[ref.QuestionID] || missingSeen[ref.QuestionID] {
				continue
			}
			missingSeen[ref.QuestionID] = true
			missing = append(missing, ref.QuestionID)
		}
		status := "ok"
		if len(missing) > 0 {
			status = "needs-revision"
		}
		checks = append(checks, PaperCheck{
			PaperID:                  paper.ID,
			PaperTitle:               paper.Title,
			Status:                   status,
			MissingQuestionIDs:       missing,
			HistoricalReferenceCount: len(paper.Questions),
		})
	}
	return checks
}

func mapKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	return out
}

func (r DeletionImpact) String() string {
	return fmt.Sprintf(
		"question %s removed=%t affectedPapers=%d",
		r.QuestionID,
		r.RemovedFromBank,
		len(r.AffectedPaperIDs),
	)
}
