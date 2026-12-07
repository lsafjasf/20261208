package courseanchor

var readingLevels = []ReadingLevel{
	{
		ID: "beginner", Label: "入门级",
		Description:  "短句、常用连接词和贴近课堂讲解的表达；事实锚点原样保留。",
		SentenceMode: "short",
	},
	{
		ID: "standard", Label: "标准级",
		Description:  "保留课程原文的技术密度，仅拆分长句并统一术语呈现。",
		SentenceMode: "standard",
	},
	{
		ID: "advanced", Label: "进阶级",
		Description:  "更紧凑的技术写法，突出 API 边界和因果关系；不改变数字与引用。",
		SentenceMode: "compact",
	},
}

var rewriteTexts = map[string]map[string]string{
	"beginner": {
		"seg-release":         "Go 1.24 在 2025 年 2 月 11 日正式推出，和 Go 1.23 相隔约 6 个月[1]。官方发行说明把 Go 1.24 叫作 2025 年 2 月到来的最新主版本，还强调会继续遵守 Go 1 兼容承诺[2]。",
		"seg-os-root":         "标准库新加入了 os.Root 类型：用 os.OpenRoot 打开一个目录以后，Root.Open、Root.Create、Root.Remove 和 Root.ReadFile 这些操作都只能在这个目录里面进行[2]。Go 团队博客把它解释成：可以在一个指定目录里做隔离文件操作的新功能[1]。",
		"seg-json-omitzero":   "encoding/json 的结构体标签里新增加了 omitzero 选项：当字段的值是零值时，序列化就会跳过这个字段。如果字段类型实现了 IsZero() bool，就用这个方法的结果来判断它是不是零值[2]。和 omitempty 比起来，omitzero 在表达“省略零值”时更清楚，也更不容易用错。",
		"seg-runtime-cleanup": "运行时提供了一种新的清理/终结机制 runtime.AddCleanup。Go 团队博客说明，它比 runtime.SetFinalizer 更灵活、更高效，也更不容易出错[1]。Go 1.24 发行说明也说明了这个清理机制和旧终结器在用法上的不同[2]。",
		"seg-testing-context": "testing 包新增 T.Context 与 B.Context 方法。返回的上下文会在测试完成、测试清理函数运行之前被取消。T.Chdir 与 B.Chdir 可以在测试或基准测试的时候切换工作目录[2]。",
	},
	"standard": {
		"seg-release":         "Go 1.24 在 2025 年 2 月 11 日正式发布，与 Go 1.23 相隔约 6 个月[1]。发行说明将 Go 1.24 称为 2025 年 2 月到来的最新主版本，同时强调继续遵守 Go 1 兼容性承诺[2]。",
		"seg-os-root":         "标准库增加了 os.Root 类型：os.OpenRoot 在打开目录后，Root.Open、Root.Create、Root.Remove 和 Root.ReadFile 等操作均被限制在该目录中[2]。Go 团队博客将其描述为在特定目录下执行隔离文件系统操作的新能力[1]。",
		"seg-json-omitzero":   "encoding/json 的结构体标签中新增 omitzero 选项：当字段为零值时，序列化将省略该字段；如果字段类型实现了 IsZero() bool，并使用该方法的结果判定是否为零[2]。和 omitempty 比较，omitzero 用于表达“省略零值”时更清晰，也更不容易误用。",
		"seg-runtime-cleanup": "运行时引入新的终结机制 runtime.AddCleanup。Go 团队博客说明，该机制比 runtime.SetFinalizer 更灵活、更高效，也更不容易出错[1]；Go 1.24 发行说明还说明了该清理机制与旧终结器的使用差异[2]。",
		"seg-testing-context": "testing 包新增 T.Context 与 B.Context 方法；返回的上下文将在测试完成并且测试清理函数运行之前取消。T.Chdir 与 B.Chdir 可用于在测试或基准测试期间切换工作目录[2]。",
	},
	"advanced": {
		"seg-release":         "Go 1.24 发布于 2025 年 2 月 11 日，与 Go 1.23 的间隔约为 6 个月[1]。发行说明将 Go 1.24 定位为 2025 年 2 月的主版本，并明确维持 Go 1 兼容性承诺[2]。",
		"seg-os-root":         "os.Root 是标准库新增的目录隔离文件系统类型：os.OpenRoot 取得根后，Root.Open、Root.Create、Root.Remove 和 Root.ReadFile 均被约束在该根目录内[2]。Go 团队博客将其定义为在指定目录内执行隔离文件系统操作的能力[1]。",
		"seg-json-omitzero":   "encoding/json 新增 omitzero 结构体标签：零值字段在序列化时省略；若字段类型实现 IsZero() bool，则以 IsZero 结果判定零值[2]。相对于 omitempty，omitzero 对“省略零值”的意图表达更明确，误用面更小。",
		"seg-runtime-cleanup": "运行时新增终结机制 runtime.AddCleanup；Go 团队博客指出，相较 runtime.SetFinalizer，它在灵活性、效率和安全性上均有改进[1]；Go 1.24 发行说明进一步界定了该清理机制与旧终结器的使用边界[2]。",
		"seg-testing-context": "testing 包新增 T.Context 与 B.Context 方法；其所返回上下文在测试结束且清理函数执行前取消。T.Chdir 与 B.Chdir 支持在测试或基准测试期间切换工作目录[2]。",
	},
}

var transformationSuffixes = map[string]string{
	"seg-release":         "timeline-facts",
	"seg-os-root":         "root-boundary",
	"seg-json-omitzero":   "zero-value-rule",
	"seg-runtime-cleanup": "cleanup-comparison",
	"seg-testing-context": "context-lifecycle",
}
