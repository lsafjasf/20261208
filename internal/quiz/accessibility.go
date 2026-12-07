package quiz

// CheckAccessibility enforces the keyboard + screen-reader rules.
// Legacy papers are exempt: they keep their original run behaviour and are
// never blocked by these newer accessibility requirements.
func CheckAccessibility(q Quiz) []Issue {
	if q.Legacy {
		return nil
	}

	issues := make([]Issue, 0)
	for _, question := range q.Questions {
		if question.Stem == "" {
			issues = append(issues, blocker(q.ID, question.ID, "A11Y_EMPTY_STEM",
				"question stem must be readable text"))
		}
		if question.Instruction == "" {
			issues = append(issues, blocker(q.ID, question.ID, "A11Y_MISSING_INSTRUCTION",
				"question type instruction must be announced, not only the stem"))
		}
		if question.Alternative == "" {
			issues = append(issues, blocker(q.ID, question.ID, "A11Y_MISSING_ALTERNATIVE",
				"keyboard/screen-reader alternative interaction must be described"))
		}

		if question.Type == TypeImage || question.ImageURL != "" {
			if question.ImageAlt == "" {
				issues = append(issues, blocker(q.ID, question.ID, "A11Y_IMAGE_WITHOUT_DESCRIPTION",
					"image question without a text description cannot be published"))
			}
		}

		if !readableTimeLimit(q.RunSettings, question) {
			issues = append(issues, blocker(q.ID, question.ID, "A11Y_TIME_LIMIT_NOT_READABLE",
				"time limit must be exposed as readable text"))
		}
		if !readableHint(q.RunSettings, question) {
			issues = append(issues, blocker(q.ID, question.ID, "A11Y_HINT_NOT_READABLE",
				"hint must be exposed as readable text"))
		}
	}
	return issues
}

// PublishAllowed reports whether any blocker prevents publication.
func PublishAllowed(issues []Issue) bool {
	for _, issue := range issues {
		if issue.Severity == SeverityBlocker {
			return false
		}
	}
	return true
}

func readableTimeLimit(run RunSettings, question Question) bool {
	limit := run.TimeLimitSeconds
	if question.TimeLimitSeconds > 0 {
		limit = question.TimeLimitSeconds
	}
	return limit > 0
}

func readableHint(run RunSettings, question Question) bool {
	hint := run.Hint
	if question.Hint != "" {
		hint = question.Hint
	}
	return hint != ""
}
