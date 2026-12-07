// Package seed 构造本地 mock 数据集（无网络、无外部文件依赖）。
// 数据刻意覆盖：多义“指针”、跨课程同措辞不同概念缺口、
// 阈值敏感的措辞相似问题。
package seed

import (
	"time"

	"questionclusters/internal/domain"
)

const (
	CourseGo       = "go-basics"
	CourseGoAdv    = "go-concurrency"
	CourseOS       = "os-basics"
	ChapterPointer = "ch3-pointer"
	ChapterClosure = "ch4-closure"
	ChapterChannel = "ch5-channel"
	ChapterOSMem   = "ch2-memory"
)

// Questions 返回内置的学生问题样本，时间固定以保证可重放。
func Questions(base time.Time) []domain.Question {
	ask := func(offsetMinutes int) time.Time {
		return base.Add(time.Duration(offsetMinutes) * time.Minute)
	}
	return []domain.Question{
		{
			ID: "q01", CourseID: CourseGo, ChapterID: ChapterPointer,
			Text:    "指针的地址和内存布局怎么理解，解引用为什么会panic",
			AskedAt: ask(2),
		},
		{
			ID: "q02", CourseID: CourseGo, ChapterID: ChapterPointer,
			Text:    "方法的指针接收者为nil时为什么还能调用，和接口nil有什么区别",
			AskedAt: ask(5),
		},
		{
			ID: "q03", CourseID: CourseGo, ChapterID: ChapterPointer,
			Text:    "这里的指针到底指什么，变量的地址打印出来和预期不一样",
			AskedAt: ask(9),
		},
		{
			ID: "q04", CourseID: CourseGo, ChapterID: ChapterPointer,
			Text:    "例子里的指针我没看懂，方法接收者为nil时输出总是和我想的对不上",
			AskedAt: ask(12),
		},
		{
			ID: "q05", CourseID: CourseGo, ChapterID: ChapterPointer,
			Text:    "指针接收者和值接收者的nil处理我想再确认一下接口实现",
			AskedAt: ask(15),
		},
		{
			ID: "q13", CourseID: CourseGo, ChapterID: ChapterPointer,
			Text:    "这个指针相关的例子我完全没看懂，不知道在讲什么",
			AskedAt: ask(18),
		},
		{
			ID: "q06", CourseID: CourseOS, ChapterID: ChapterOSMem,
			Text:    "操作系统里的指针地址和虚拟内存映射是什么关系",
			AskedAt: ask(20),
		},
		{
			ID: "q07", CourseID: CourseGo, ChapterID: ChapterClosure,
			Text:    "闭包捕获外部变量后为什么会发生变量逃逸",
			AskedAt: ask(25),
		},
		{
			ID: "q08", CourseID: CourseGo, ChapterID: ChapterClosure,
			Text:    "循环里启动goroutine，闭包拿到的循环变量为什么总是最后一个",
			AskedAt: ask(28),
		},
		{
			ID: "q09", CourseID: CourseGoAdv, ChapterID: ChapterChannel,
			Text:    "关闭已经close的通道为什么会panic，发送方怎么感知关闭",
			AskedAt: ask(33),
		},
		{
			ID: "q10", CourseID: CourseGoAdv, ChapterID: ChapterChannel,
			Text:    "无缓冲通道在select里一直阻塞，应该怎么排查",
			AskedAt: ask(36),
		},
		{
			ID: "q11", CourseID: CourseOS, ChapterID: ChapterOSMem,
			Text:    "进程从就绪到运行的调度状态切换条件是什么",
			AskedAt: ask(40),
		},
		{
			ID: "q12", CourseID: CourseOS, ChapterID: ChapterOSMem,
			Text:    "进程调度时CPU上下文切换具体保存了哪些状态",
			AskedAt: ask(43),
		},
		{
			ID: "q14", CourseID: CourseGo, ChapterID: ChapterChannel,
			Text:    "作业提交后页面一直转圈加载不出来",
			AskedAt: ask(46),
		},
		{
			ID: "q15", CourseID: CourseGo, ChapterID: ChapterChannel,
			Text:    "提交作业之后页面转圈很久都加载不出来",
			AskedAt: ask(47),
		},
		{
			ID: "q16", CourseID: CourseGo, ChapterID: ChapterChannel,
			Text:    "晚上提交作业网页卡顿打不开",
			AskedAt: ask(48),
		},
	}
}
