package quiz

import "sort"

// CheckConsistency verifies that labels, options and the declared answer
// agree with each other for every question. A quiz whose answer cannot be
// derived from its own option set can never be completable.
func CheckConsistency(q Quiz) (bool, []Issue) {
	issues := make([]Issue, 0)

	for _, question := range q.Questions {
		seen := map[string]bool{}
		for _, option := range question.Options {
			if option.ID == "" {
				issues = append(issues, blocker(q.ID, question.ID, "CONSISTENCY_EMPTY_OPTION_ID",
					"option with empty id is not addressable"))
			}
			if seen[option.ID] {
				issues = append(issues, blocker(q.ID, question.ID, "CONSISTENCY_DUPLICATE_OPTION_ID",
					"duplicate option id: "+option.ID))
			}
			seen[option.ID] = true
			if option.Label == "" {
				issues = append(issues, blocker(q.ID, question.ID, "CONSISTENCY_EMPTY_LABEL",
					"option "+option.ID+" has an empty label"))
			}
		}

		if len(question.Answer) == 0 {
			issues = append(issues, blocker(q.ID, question.ID, "CONSISTENCY_NO_ANSWER",
				"question declares no answer"))
		}

		switch question.Type {
		case TypeSingleChoice, TypeMultiple, TypeImage:
			correctOptions := 0
			for _, answerID := range question.Answer {
				if !seen[answerID] {
					issues = append(issues, blocker(q.ID, question.ID, "CONSISTENCY_ANSWER_NOT_AN_OPTION",
						"answer id "+answerID+" is not present among the options"))
				}
			}
			for _, option := range question.Options {
				if option.Correct {
					correctOptions++
				}
				markedCorrect := contains(question.Answer, option.ID)
				if option.Correct != markedCorrect {
					issues = append(issues, blocker(q.ID, question.ID, "CONSISTENCY_CORRECT_FLAG_MISMATCH",
						"option "+option.ID+" correct flag disagrees with the answer list"))
				}
			}
			if question.Type == TypeSingleChoice && correctOptions != 1 {
				issues = append(issues, blocker(q.ID, question.ID, "CONSISTENCY_SINGLE_CHOICE_CARDINALITY",
					"single-choice question must have exactly one correct option"))
			}
			if question.Type == TypeMultiple && correctOptions < 2 {
				issues = append(issues, blocker(q.ID, question.ID, "CONSISTENCY_MULTIPLE_CARDINALITY",
					"multiple-choice question must have at least two correct options"))
			}
		case TypeFillBlank:
			if len(question.Options) != 0 {
				issues = append(issues, blocker(q.ID, question.ID, "CONSISTENCY_FILLBLANK_OPTIONS",
					"fill-blank question must not carry choice options"))
			}
			for _, answer := range question.Answer {
				if answer == "" {
					issues = append(issues, blocker(q.ID, question.ID, "CONSISTENCY_EMPTY_TEXT_ANSWER",
						"fill-blank answer contains an empty string"))
				}
			}
		default:
			issues = append(issues, blocker(q.ID, question.ID, "CONSISTENCY_UNKNOWN_TYPE",
				"unknown question type: "+question.Type))
		}
	}

	return len(issues) == 0, issues
}

func contains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

// SortedAnswer returns a copy of answer sorted for stable comparison.
func SortedAnswer(answer []string) []string {
	out := append([]string(nil), answer...)
	sort.Strings(out)
	return out
}

func blocker(quizID, questionID, code, message string) Issue {
	return Issue{
		Code:     code,
		Severity: SeverityBlocker,
		QuizID:   quizID,
		Question: questionID,
		Message:  message,
	}
}
