package quiz

import (
	"fmt"
	"sort"
)

// RevisionReason explains why a paper or its run configuration changed.
type RevisionReason struct {
	Code          string `json:"code"`
	QuizID        string `json:"quizId"`
	QuestionID    string `json:"questionId,omitempty"`
	Reason        string `json:"reason"`
	BlocksPublish bool   `json:"blocksPublish"`
}

// Validate runs every check and produces the structured report together
// with the per-question keyboard/screen-reader simulation traces.
func Validate(q Quiz, profile KeyboardProfile) (Report, []QuestionSimulation) {
	report := Report{
		QuizID:  q.ID,
		Version: q.Version,
		Legacy:  q.Legacy,
		Issues:  make([]Issue, 0),
	}

	consistencyOK, consistencyIssues := CheckConsistency(q)
	report.ConsistencyOK = consistencyOK
	report.Issues = append(report.Issues, consistencyIssues...)

	// A consistent paper can always be answered through its original
	// (mouse/touch) interaction; inconsistent papers cannot be answered at all.
	report.MouseCompletable = consistencyOK

	report.Issues = append(report.Issues, CheckAccessibility(q)...)

	simulations := RunSimulation(q, profile)
	allKeyboard := true
	allAnnounced := true
	legacyGates := q.Legacy
	for _, simulation := range simulations {
		if !simulation.AnswerReproduced || !simulation.ReachedSubmit || simulation.Error != "" {
			allKeyboard = false
			if !legacyGates {
				report.Issues = append(report.Issues, blocker(q.ID, simulation.QuestionID,
					"KEYBOARD_ANSWER_REGRESSION",
					fmt.Sprintf("keyboard/screen-reader path cannot reproduce the same answer: %s", simulation.Error)))
			}
		}
		if len(simulation.MissingAnnouncements) > 0 {
			allAnnounced = false
			if !legacyGates {
				report.Issues = append(report.Issues, blocker(q.ID, simulation.QuestionID,
					"A11Y_INCOMPLETE_ANNOUNCEMENT",
					"screen reader does not announce: "+joinSorted(simulation.MissingAnnouncements)))
			}
		}
	}

	// Legacy papers keep their original run settings: the keyboard and
	// screen-reader results are recorded but never act as publication gates.
	report.KeyboardCompletable = allKeyboard
	report.ScreenReaderComplete = allAnnounced
	return report, simulations
}

// DeriveRevisionReasons turns blocker findings into human-readable reasons,
// and always records the deliberate interaction-mode replacement.
func DeriveRevisionReasons(q Quiz, report Report) []RevisionReason {
	reasons := make([]RevisionReason, 0, len(report.Issues)+1)

	reasons = append(reasons, RevisionReason{
		Code:          "INTERACTION_REPLACED",
		QuizID:        q.ID,
		Reason:        "测验改用键盘与读屏操作，保留同一答案并要求题型说明、替代交互、时间限制与提示均可读",
		BlocksPublish: false,
	})

	for _, issue := range report.Issues {
		if issue.Severity != SeverityBlocker {
			continue
		}
		reasons = append(reasons, RevisionReason{
			Code:          issue.Code,
			QuizID:        issue.QuizID,
			QuestionID:    issue.Question,
			Reason:        issue.Message,
			BlocksPublish: true,
		})
	}
	return reasons
}

// LegacySnapshot preserves a legacy paper's original run configuration
// byte-for-byte (field order follows RunSettings) for the run-config report.
type LegacySnapshot struct {
	QuizID      string      `json:"quizId"`
	Version     int         `json:"version"`
	RunSettings RunSettings `json:"runSettings"`
	Preserved   bool        `json:"preserved"`
}

func joinSorted(items []string) string {
	sorted := append([]string(nil), items...)
	sort.Strings(sorted)
	out := ""
	for index, item := range sorted {
		if index > 0 {
			out += ", "
		}
		out += item
	}
	return out
}
