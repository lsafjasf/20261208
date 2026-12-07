package hwdiag

import (
	"fmt"
	"sort"
	"strings"
)

type modelResult struct {
	cause      string
	confidence float64
	signals    []string
	basis      string
	concept    string
}

// classifySubmission 仅依据“提交版本 + 评分证据 + 题目模式目录”分类。
// 高错误率本身不是任何个人错因（尤其粗心）的推断依据。
func classifySubmission(qv *QuestionVersion, sub Submission, ge GradingEvidence) modelResult {
	signals := []string{}
	if ge.Correct {
		signals = append(signals, "grading:correct", "key:match")
		return modelResult{
			cause: "correct", confidence: 0.99, signals: signals,
			basis: fmt.Sprintf("提交版本 %s 的作答与 %s 标准答案一致，评分证据 correct=true。",
				sub.Version, qv.Version),
		}
	}
	signals = append(signals, "grading:wrong")

	if slip, ok := slipSignal(sub, ge, qv); ok {
		signals = append(signals, slip.signal)
		return modelResult{
			cause: "carelessness", confidence: slip.confidence,
			signals: signals, basis: slip.basis,
		}
	}
	if p := matchPattern(qv, sub.Normalized); p != nil {
		signal := "pattern:" + p.Signal
		signals = append(signals, signal)
		return modelResult{
			cause: p.Cause, confidence: 0.88, signals: signals,
			basis: fmt.Sprintf("作答 %q 命中 %s 模式（%s）：%s。",
				sub.Answer, qv.Version, p.Signal, p.Description),
			concept: p.Concept,
		}
	}
	signals = append(signals, "numeric:unmatched")
	return modelResult{
		cause: "calculation_error", confidence: 0.45, signals: signals,
		basis: "作答为数值但未命中已知错因模式，也缺少步骤证据，保守归为计算失误候选，等待教师复核。",
	}
}

type slipSpec struct {
	signal     string
	confidence float64
	basis      string
}

// slipSignal 只承认逐条作答/量规证据支持的粗心信号，
// 不允许因为班级或题目错误率高而把个人归因为粗心。
func slipSignal(sub Submission, ge GradingEvidence, qv *QuestionVersion) (slipSpec, bool) {
	if len(ge.Steps) == 0 {
		return slipSpec{}, false
	}
	final := ge.Steps[len(ge.Steps)-1]
	priorFull := true
	for _, st := range ge.Steps[:len(ge.Steps)-1] {
		if st.Awarded != st.Max {
			priorFull = false
		}
	}
	if !priorFull || final.Awarded != 0 {
		return slipSpec{}, false
	}
	if isDigitTranspose(sub.Normalized, qv.CorrectAnswers) {
		return slipSpec{
			signal: "slip:digit-transpose", confidence: 0.72,
			basis: fmt.Sprintf("作答 %q 与标准答案 %s 仅数字顺序错位，且评分步骤显示方法正确，判定为誊写/笔误类粗心信号。",
				sub.Answer, formatKeys(qv.CorrectAnswers)),
		}, true
	}
	return slipSpec{
		signal: "slip:final-step-arithmetic", confidence: 0.58,
		basis: "评分量规显示前面的方法步骤均得分、仅最后计算/誊写步骤失分，存在逐条作答证据支持的粗心嫌疑（仍需教师确认）。",
	}, true
}

func isDigitTranspose(normalized string, keys []string) bool {
	digits := func(s string) string {
		var b strings.Builder
		for _, r := range s {
			if r >= '0' && r <= '9' {
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	target := digits(normalized)
	for _, key := range keys {
		k := digits(key)
		if len(k) >= 2 && len(k) == len(target) && sortedRunes(k) == sortedRunes(target) && k != target {
			return true
		}
	}
	return false
}

func sortedRunes(s string) string {
	rs := []rune(s)
	sort.Slice(rs, func(i, j int) bool { return rs[i] < rs[j] })
	return string(rs)
}

func formatKeys(keys []string) string {
	return "[" + strings.Join(keys, ",") + "]"
}
