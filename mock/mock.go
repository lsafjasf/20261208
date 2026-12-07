package mock

import (
	"fmt"
	"math/rand/v2"

	"questionbank/bank"
)

type Demo struct {
	Banks            []bank.Bank
	Papers           []bank.ExamPaper
	DeleteQuestionID string
}

var distractorPool = []string{
	"以上说法均不成立",
	"缺少题干中的限制条件",
	"混淆了相邻知识点",
	"仅适用于旧版教材",
	"结果需要取反",
	"与题干条件无关",
	"单位换算错误",
	"属于另一门课程的口径",
}

// Distractors is fully local and deterministic for a given seed.
func Distractors(seed uint64, count int) []string {
	if count <= 0 {
		return nil
	}
	if count > len(distractorPool) {
		count = len(distractorPool)
	}
	r := rand.New(rand.NewPCG(seed, seed+1))
	indexes := r.Perm(len(distractorPool))
	out := make([]string, 0, count)
	for _, idx := range indexes[:count] {
		out = append(out, distractorPool[idx])
	}
	return out
}

// Variant creates a locally mocked sibling of base. The marker is retained by
// Merge and prevents the variant from being collapsed into the reference.
func Variant(base bank.Question, id, answer, note, course string) bank.Question {
	v := base
	v.ID = id
	v.Answer = answer
	v.Courses = []string{course}
	v.Options = append([]string{answer}, Distractors(uint64(len(id)+len(answer)), 3)...)
	v.Distractors = Distractors(uint64(len(answer)+7), 3)
	v.Variant = &bank.Variant{
		GroupID:     "mock-" + base.ID,
		ReferenceID: base.ID,
		AnswerDifference: bank.AnswerDifference{
			Reference: base.Answer,
			Variant:   answer,
			Note:      note,
		},
		ApplicableCourses: []string{course},
	}
	return v
}

func BuildDemo() Demo {
	binary := bank.Question{
		ID:             "q-binary-dec",
		Stem:           "在二进制下，1+1 等于多少？",
		Answer:         "10",
		KnowledgePoint: "二进制运算",
		Courses:        []string{"计算机基础"},
		Distractors:    Distractors(1, 3),
	}
	binary.Courses = mergeCourses(binary.Courses, "计算机科学导论")

	binaryMath := Variant(
		binary,
		"q-binary-math",
		"2",
		"十进制课程按数值 2 作答",
		"基础数学",
	)

	httpBase := bank.Question{
		ID:             "q-http-404",
		Stem:           "HTTP 状态码 404 表示什么？",
		Answer:         "资源未找到",
		KnowledgePoint: "HTTP 状态码",
		Courses:        []string{"计算机网络"},
		Distractors:    Distractors(2, 3),
	}

	bankA := bank.Bank{
		Name: "旧题库",
		Questions: []bank.Question{
			binary,
			binaryMath,
			{
				ID:             "q-binary-duplicate",
				Stem:           "在二进制下, 1 + 1 等于多少?",
				Answer:         "10",
				KnowledgePoint: "二进制运算",
				Courses:        []string{"计算机基础"},
				Distractors:    Distractors(3, 3),
			},
			httpBase,
		},
	}

	httpVariant := Variant(
		httpBase,
		"q-http-request-error",
		"请求语法错误",
		"Web 课程将 404 作为客户端请求错误的示例",
		"Web 开发",
	)
	bankB := bank.Bank{
		Name: "新题库",
		Questions: []bank.Question{
			httpVariant,
			{
				ID:             "q-http-404-copy",
				Stem:           "HTTP状态码404表示什么?",
				Answer:         "资源未找到",
				KnowledgePoint: "HTTP 状态码",
				Courses:        []string{"软件工程"},
				Distractors:    Distractors(4, 2),
			},
			{
				ID:             "q-tcp-handshake",
				Stem:           "TCP 三次握手的主要作用是什么？",
				Answer:         "建立可靠连接",
				KnowledgePoint: "TCP 连接管理",
				Courses:        []string{"计算机网络"},
				Distractors:    Distractors(5, 3),
			},
		},
	}

	return Demo{
		Banks: []bank.Bank{bankA, bankB},
		Papers: []bank.ExamPaper{
			{
				ID:     "paper-2024-final",
				Title:  "2024 期末试卷",
				Course: "计算机网络",
				Questions: []bank.ExamReference{
					{QuestionID: "q-http-404", Position: 1, Points: 10},
					{QuestionID: "q-tcp-handshake", Position: 2, Points: 20},
				},
			},
			{
				ID:     "paper-2025-makeup",
				Title:  "2025 补考试卷",
				Course: "Web 开发",
				Questions: []bank.ExamReference{
					{QuestionID: "q-http-request-error", Position: 1, Points: 10},
					{QuestionID: "q-http-404-copy", Position: 2, Points: 15},
				},
			},
			{
				ID:     "paper-math-quiz",
				Title:  "基础数学小测",
				Course: "基础数学",
				Questions: []bank.ExamReference{
					{QuestionID: "q-binary-math", Position: 1, Points: 5},
				},
			},
		},
		DeleteQuestionID: "q-http-404",
	}
}

func mergeCourses(existing []string, course string) []string {
	for _, item := range existing {
		if item == course {
			return existing
		}
	}
	return append(existing, course)
}

func (d Demo) String() string {
	return fmt.Sprintf("demo banks=%d papers=%d", len(d.Banks), len(d.Papers))
}
