package mocksem

import "questionclusters/internal/domain"

// DefaultRules 是内置 mock 规则表。
// 多义词（指针/闭包/通道/进程）在缺少上下文证据时只产出带
// Polysemy 标记的兜底概念，避免把不同概念缺口误判为同一簇。
func DefaultRules() []Rule {
	return []Rule{
		{
			Keyword: "接口",
			ContextRules: []ContextRule{
				{
					ContextTokens: []string{"nil", "实现", "断言"},
					Concept:       domain.Concept{Name: "nil接口与类型断言", Confidence: 0.84},
				},
			},
			Fallback: domain.Concept{Name: "接口(待消歧)", Confidence: 0.4},
		},
		{
			Keyword: "指针",
			ContextRules: []ContextRule{
				{
					ContextTokens: []string{"地址", "内存", "解引用"},
					Concept:       domain.Concept{Name: "指针地址与解引用", Confidence: 0.9},
				},
				{
					ContextTokens: []string{"虚拟内存映射", "虚拟", "映射"},
					Concept:       domain.Concept{Name: "虚拟内存地址映射", Confidence: 0.89},
				},
				{
					ContextTokens: []string{"接收者", "方法", "nil", "接口"},
					Concept:       domain.Concept{Name: "nil指针接收者", Confidence: 0.88},
				},
			},
			Fallback: domain.Concept{Name: "指针(待消歧)", Confidence: 0.4},
		},
		{
			Keyword: "闭包",
			ContextRules: []ContextRule{
				{
					ContextTokens: []string{"捕获", "变量", "逃逸"},
					Concept:       domain.Concept{Name: "闭包变量捕获", Confidence: 0.87},
				},
				{
					ContextTokens: []string{"goroutine", "循环", "协程"},
					Concept:       domain.Concept{Name: "循环变量与goroutine", Confidence: 0.86},
				},
			},
			Fallback: domain.Concept{Name: "闭包(待消歧)", Confidence: 0.4},
		},
		{
			Keyword: "切片",
			ContextRules: []ContextRule{
				{
					ContextTokens: []string{"扩容", "容量", "cap", "append"},
					Concept:       domain.Concept{Name: "切片扩容与容量", Confidence: 0.85},
				},
			},
			Fallback: domain.Concept{Name: "切片(待消歧)", Confidence: 0.4},
		},
		{
			Keyword: "通道",
			ContextRules: []ContextRule{
				{
					ContextTokens: []string{"关闭", "close", "panic"},
					Concept:       domain.Concept{Name: "关闭通道与panic", Confidence: 0.85},
				},
				{
					ContextTokens: []string{"select", "阻塞", "缓冲"},
					Concept:       domain.Concept{Name: "通道阻塞与select", Confidence: 0.84},
				},
			},
			Fallback: domain.Concept{Name: "通道(待消歧)", Confidence: 0.4},
		},
		{
			Keyword: "进程",
			ContextRules: []ContextRule{
				{
					ContextTokens: []string{"调度", "状态", "切换", "CPU"},
					Concept:       domain.Concept{Name: "进程调度与状态", Confidence: 0.86},
				},
			},
			Fallback: domain.Concept{Name: "进程(待消歧)", Confidence: 0.4},
		},
	}
}
