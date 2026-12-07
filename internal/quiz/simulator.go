package quiz

import (
	"fmt"
)

// KeyStep is one keyboard/screen-reader operation stored in the local mock.
type KeyStep struct {
	ID           string `json:"id"`
	Action       string `json:"action"`
	Key          string `json:"key,omitempty"`
	TargetRole   string `json:"targetRole,omitempty"`
	MustAnnounce string `json:"mustAnnounce,omitempty"`
	// AppliesTo limits a step: all, choice, fill or image.
	AppliesTo string `json:"appliesTo,omitempty"`
	// PerAnswer repeats the step once per correct answer entry.
	PerAnswer bool `json:"perAnswer,omitempty"`
}

// KeyboardProfile is the local mock procedure used by the tests.
type KeyboardProfile struct {
	Version     string    `json:"version"`
	Description string    `json:"description,omitempty"`
	Steps       []KeyStep `json:"steps"`
}

// TraceEntry records one replayed interaction.
type TraceEntry struct {
	Sequence  int    `json:"sequence"`
	Action    string `json:"action"`
	Key       string `json:"key,omitempty"`
	Role      string `json:"role,omitempty"`
	Announced string `json:"announced,omitempty"`
	Selected  bool   `json:"selected,omitempty"`
}

// QuestionSimulation is the replay result for one question.
type QuestionSimulation struct {
	QuestionID           string       `json:"questionId"`
	KeyboardOnly         bool         `json:"keyboardOnly"`
	ReachedSubmit        bool         `json:"reachedSubmit"`
	AnswerReproduced     bool         `json:"answerReproduced"`
	SelectedAnswer       []string     `json:"selectedAnswer"`
	Announcements        []string     `json:"announcements"`
	MissingAnnouncements []string     `json:"missingAnnouncements"`
	Trace                []TraceEntry `json:"trace"`
	Error                string       `json:"error,omitempty"`
}

type focusNode struct {
	role     string
	announce string
	optionID string
	correct  bool
}

// RunSimulation replays the keyboard profile against every question.
func RunSimulation(q Quiz, profile KeyboardProfile) []QuestionSimulation {
	results := make([]QuestionSimulation, 0, len(q.Questions))
	for _, question := range q.Questions {
		results = append(results, simulateQuestion(q.RunSettings, question, profile))
	}
	return results
}

func simulateQuestion(run RunSettings, question Question, profile KeyboardProfile) QuestionSimulation {
	result := QuestionSimulation{
		QuestionID:    question.ID,
		KeyboardOnly:  true,
		Announcements: []string{},
		Trace:         []TraceEntry{},
	}

	nodes := buildNodes(run, question)
	focusIndex := -1
	selected := map[string]bool{}
	typedAnswer := ""
	announcedRoles := map[string]bool{}
	seq := 0

	record := func(step KeyStep, node *focusNode, selectedNow bool) {
		seq++
		entry := TraceEntry{Sequence: seq, Action: step.Action, Key: step.Key, Role: step.TargetRole, Selected: selectedNow}
		if node != nil {
			entry.Role = node.role
			entry.Announced = node.announce
			result.Announcements = append(result.Announcements, node.announce)
			if node.announce != "" {
				announcedRoles[node.role] = true
			}
		}
		result.Trace = append(result.Trace, entry)
	}

	findByRole := func(role string) int {
		for index, node := range nodes {
			if node.role == role {
				return index
			}
		}
		return -1
	}

	for _, step := range profile.Steps {
		if !applies(step, question) {
			continue
		}
		repeat := 1
		if step.PerAnswer {
			repeat = len(question.Answer)
		}
		for iteration := 0; iteration < repeat; iteration++ {
			switch step.Action {
			case "announce":
				index := findByRole(step.MustAnnounce)
				if index < 0 {
					result.Error = "announcement target not found: " + step.MustAnnounce
					return result
				}
				node := nodes[index]
				record(step, &node, false)
			case "focus_next":
				node, next, ok := nextNode(nodes, focusIndex, step.TargetRole)
				if !ok {
					result.Error = "no focusable node for role: " + step.TargetRole
					return result
				}
				focusIndex = next
				record(step, &node, false)
			case "select_correct_answer":
				target := nextCorrectOption(nodes, focusIndex, selected)
				if target < 0 {
					result.Error = "no further correct option reachable by keyboard"
					return result
				}
				for focusIndex < target {
					focusIndex++
					pass := nodes[focusIndex]
					record(KeyStep{Action: "focus_next", Key: "ArrowDown"}, &pass, false)
				}
				option := nodes[focusIndex]
				selected[option.optionID] = true
				record(step, &option, true)
			case "enter_text":
				index := findByRole("textfield")
				if index < 0 {
					result.Error = "text field not reachable by keyboard"
					return result
				}
				focusIndex = index
				typedAnswer = question.Answer[0]
				node := nodes[index]
				node.announce = typedAnswer
				record(step, &node, false)
			case "submit":
				result.ReachedSubmit = true
				record(step, nil, false)
			default:
				result.Error = "unknown profile action: " + step.Action
				return result
			}
		}
	}

	if question.Type == TypeFillBlank {
		result.SelectedAnswer = []string{typedAnswer}
		result.AnswerReproduced = typedAnswer != "" && contains(question.Answer, typedAnswer)
	} else {
		for id := range selected {
			result.SelectedAnswer = append(result.SelectedAnswer, id)
		}
		result.SelectedAnswer = SortedAnswer(result.SelectedAnswer)
		result.AnswerReproduced = equalStrings(result.SelectedAnswer, SortedAnswer(question.Answer))
	}

	result.MissingAnnouncements = missingAnnouncements(run, question, announcedRoles, nodes)
	return result
}

func nextNode(nodes []focusNode, focusIndex int, role string) (focusNode, int, bool) {
	next := focusIndex + 1
	for next < len(nodes) && nodes[next].role != role {
		next++
	}
	if next >= len(nodes) {
		return focusNode{}, -1, false
	}
	return nodes[next], next, true
}

func buildNodes(run RunSettings, question Question) []focusNode {
	limit := run.TimeLimitSeconds
	if question.TimeLimitSeconds > 0 {
		limit = question.TimeLimitSeconds
	}
	hint := run.Hint
	if question.Hint != "" {
		hint = question.Hint
	}

	nodes := []focusNode{
		{role: "stem", announce: question.Stem},
		{role: "instruction", announce: question.Instruction},
		{role: "alternative", announce: question.Alternative},
		{role: "timeLimit", announce: fmt.Sprintf("时间限制：%d 秒", limit)},
		{role: "hint", announce: "提示：" + hint},
	}
	if question.Type == TypeImage || question.ImageURL != "" {
		nodes = append(nodes, focusNode{role: "alt", announce: question.ImageAlt})
	}
	for _, option := range question.Options {
		nodes = append(nodes, focusNode{
			role:     "option",
			announce: option.Label,
			optionID: option.ID,
			correct:  option.Correct,
		})
	}
	if question.Type == TypeFillBlank {
		nodes = append(nodes, focusNode{role: "textfield", announce: "文本输入框"})
	}
	nodes = append(nodes, focusNode{role: "submit", announce: "提交"})
	return nodes
}

func applies(step KeyStep, question Question) bool {
	switch step.AppliesTo {
	case "", "all":
		return true
	case "choice":
		return question.Type != TypeFillBlank
	case "fill":
		return question.Type == TypeFillBlank
	case "image":
		return question.Type == TypeImage || question.ImageURL != ""
	default:
		return false
	}
}

func nextCorrectOption(nodes []focusNode, focusIndex int, selected map[string]bool) int {
	start := focusIndex
	if start < 0 {
		start = 0
	}
	for index := start; index < len(nodes); index++ {
		node := nodes[index]
		if node.role == "option" && node.correct && !selected[node.optionID] {
			return index
		}
	}
	return -1
}

func missingAnnouncements(run RunSettings, question Question, seen map[string]bool, nodes []focusNode) []string {
	required := []string{"stem", "instruction", "alternative", "timeLimit", "hint"}
	if question.Type == TypeImage || question.ImageURL != "" {
		required = append(required, "alt")
	}
	missing := make([]string, 0)
	for _, role := range required {
		if !seen[role] {
			missing = append(missing, role)
		}
	}
	for _, node := range nodes {
		if node.role == "option" && !seen["option"] {
			missing = append(missing, "option:"+node.optionID)
		}
	}
	if question.Type == TypeFillBlank && !seen["textfield"] {
		missing = append(missing, "textfield")
	}
	return missing
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}
