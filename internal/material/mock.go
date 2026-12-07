package material

// MockV1 is the initial course bundle. It deliberately contains:
//   - one concept ("go-scheduling") taught in two materials, producing
//     duplicate cards that must be merged with both sources retained;
//   - one fact with no answer and one with no phrasings, exercising the
//     completeness rejection path.
func MockV1() []Material {
	return []Material{
		{
			ID:      "mat-go-basics",
			Title:   "Go 语言基础",
			Version: "v1",
			Sections: []Section{
				{
					ID:      "sec-goroutine",
					Heading: "Goroutine 调度",
					Facts: []Fact{
						{
							Concept: "go-scheduling",
							Answer:  "Go 运行时用 GMP 模型调度 goroutine：G 是 goroutine，M 是操作系统线程，P 持有本地任务队列。",
							Phrasings: []string{
								"Go 的 GMP 模型分别指什么？",
								"用自己的话解释 goroutine 是如何被调度的？",
								"G、M、P 三者在 Go 调度器里各扮演什么角色？",
							},
						},
						{
							Concept: "goroutine-stack",
							Answer:  "goroutine 栈初始很小，并按需分段增长和缩容。",
							Phrasings: []string{
								"goroutine 的栈大小是固定的吗？",
								"为什么可以轻松创建上万个 goroutine？",
							},
						},
						{
							// Missing answer: must be rejected.
							Concept:   "preempt-point",
							Phrasings: []string{"Go 在什么时机发生抢占式调度？"},
						},
					},
				},
			},
		},
		{
			ID:      "mat-runtime-internals",
			Title:   "运行时原理",
			Version: "v1",
			Sections: []Section{
				{
					ID:      "sec-scheduler",
					Heading: "调度器细节",
					Facts: []Fact{
						{
							// Duplicate concept, different wording and source.
							Concept: "go-scheduling",
							Answer:  "Go 运行时用 GMP 模型调度 goroutine：G 是 goroutine，M 是操作系统线程，P 持有本地任务队列。",
							Phrasings: []string{
								"简述 Go 调度器的 GMP 设计？",
								"为什么 P 的数量默认等于 GOMAXPROCS？",
							},
						},
						{
							// Missing phrasings (stem): must be rejected.
							Concept: "netpoll",
							Answer:  "网络轮询器把就绪的连接重新交回 P 的任务队列。",
						},
						{
							// Complete card whose only source disappears in v2.
							Concept: "sysmon",
							Answer:  "sysmon 是独立的监控线程，负责抢占、抢占网络轮询和强制 GC。",
							Phrasings: []string{
								"sysmon 线程在 Go 运行时里负责什么？",
								"没有 P 也能运行的那个监控线程叫什么？",
							},
						},
					},
				},
			},
		},
	}
}

// MockV2 simulates a course update: the entire runtime-internals material is
// removed, which orphans the fact that only had that source. The merged
// GMP card keeps its basics material source and stays active.
func MockV2() []Material {
	return []Material{
		{
			ID:      "mat-go-basics",
			Title:   "Go 语言基础（修订版）",
			Version: "v2",
			Sections: []Section{
				{
					ID:      "sec-goroutine",
					Heading: "Goroutine 调度",
					Facts: []Fact{
						{
							Concept: "go-scheduling",
							Answer:  "Go 运行时用 GMP 模型调度 goroutine：G 是 goroutine，M 是操作系统线程，P 持有本地任务队列。",
							Phrasings: []string{
								"Go 的 GMP 模型分别指什么？",
								"用自己的话解释 goroutine 是如何被调度的？",
								"G、M、P 三者在 Go 调度器里各扮演什么角色？",
							},
						},
						{
							Concept: "goroutine-stack",
							Answer:  "goroutine 栈初始很小，并按需分段增长和缩容。",
							Phrasings: []string{
								"goroutine 的栈大小是固定的吗？",
								"为什么可以轻松创建上万个 goroutine？",
							},
						},
					},
				},
				{
					// New section with a fresh fact introduced in v2.
					ID:      "sec-channels",
					Heading: "Channel 语义",
					Facts: []Fact{
						{
							Concept: "channel-block",
							Answer:  "无缓冲 channel 的发送会阻塞，直到另一个 goroutine 开始接收。",
							Phrasings: []string{
								"向无缓冲 channel 发送数据为什么会阻塞？",
								"无缓冲 channel 和带缓冲 channel 在发送语义上有何不同？",
							},
						},
					},
				},
			},
		},
	}
}
