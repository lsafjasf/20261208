package courseanchor

const (
	CourseID = "course-go124-stdlib-anchors"

	releaseText  = "Go 1.24 于 2025 年 2 月 11 日正式发布，距离 Go 1.23 约 6 个月[1]。发行说明把 Go 1.24 称为 2025 年 2 月到来的最新主版本，并强调继续遵守 Go 1 兼容性承诺[2]。"
	osRootText   = "标准库新增 os.Root 类型：os.OpenRoot 打开一个目录后，Root.Open、Root.Create、Root.Remove 和 Root.ReadFile 等操作都限制在该目录内[2]。Go 团队博客把它描述为在特定目录下执行隔离文件系统操作的新能力[1]。"
	omitzeroText = "encoding/json 的结构体标签新增 omitzero 选项：字段值为零值时，序列化会省略该字段；如果字段类型实现了 IsZero() bool，则以该方法结果判断是否为零[2]。与 omitempty 相比，omitzero 在表达“省略零值”时更清晰，也更不容易误用。"
	cleanupText  = "运行时提供新的终结机制 runtime.AddCleanup。Go 团队博客说明，它比 runtime.SetFinalizer 更灵活、更高效，也更不容易出错[1]；Go 1.24 发行说明同时描述了该清理机制与旧终结器的使用差异[2]。"
	testingText  = "testing 包新增 T.Context 与 B.Context 方法；返回的上下文会在测试完成并且测试清理函数运行之前取消。T.Chdir 与 B.Chdir 则可在测试或基准测试期间更改工作目录[2]。"
)

func NewCourse() Course {
	terms := []Term{
		{
			ID:                  "term-os-root",
			Surface:             "os.Root",
			CanonicalDefinition: "os.Root 表示一个被限定在单个目录内的文件系统根；通过它发起的 Open、Create、Remove、ReadFile 等操作都以该目录为边界。",
			AnchorID:            "anc-term-os-root",
			Aliases:             []string{"Root", "受限根目录"},
		},
		{
			ID:                  "term-omitzero",
			Surface:             "omitzero",
			CanonicalDefinition: "omitzero 是 encoding/json 结构体标签选项；字段等于类型零值，或其 IsZero() bool 方法返回 true 时，JSON 序列化省略该字段。",
			AnchorID:            "anc-term-omitzero",
			Aliases:             []string{"omitzero 标签"},
		},
		{
			ID:                  "term-add-cleanup",
			Surface:             "runtime.AddCleanup",
			CanonicalDefinition: "runtime.AddCleanup 是 Go 1.24 新增的运行时清理/终结机制，用于注册比 runtime.SetFinalizer 更灵活、高效且不易误用的清理动作。",
			AnchorID:            "anc-term-add-cleanup",
			Aliases:             []string{"AddCleanup", "清理机制"},
		},
		{
			ID:                  "term-test-context",
			Surface:             "T.Context",
			CanonicalDefinition: "testing.T.Context 返回测试使用的上下文；该上下文会在测试完成且已注册清理函数运行之前取消，B.Context 对基准测试提供同样语义。",
			AnchorID:            "anc-code-t-context",
			Aliases:             []string{"B.Context", "测试上下文"},
		},
	}

	c := Course{
		SchemaVersion:  SchemaVersion,
		CourseID:       CourseID,
		Title:          "Go 1.24 标准库事实锚点课",
		Language:       "zh-CN",
		SourceStandard: "Go 1.24 standard library",
		LockedAt:       "2026-12-08T09:00:00+08:00",
		LockAlgorithm:  "sha256(canonical-json(course-package-without-lock-sha256))",
		SourceRevision: "go1.24.0 + go.dev/blog/go1.24 + go.dev/doc/go1.24",
		Segments: []Segment{
			{
				ID:        "seg-release",
				Order:     1,
				Title:     "Go 1.24 的发布时间",
				Text:      releaseText,
				AnchorIDs: []string{"anc-release-version", "anc-release-date", "anc-release-gap", "anc-cite-blog-release", "anc-cite-notes-release"},
				TermIDs:   nil,
			},
			{
				ID:        "seg-os-root",
				Order:     2,
				Title:     "用 os.Root 限定文件操作",
				Text:      osRootText,
				AnchorIDs: []string{"anc-term-os-root", "anc-api-open-root", "anc-api-root-methods", "anc-cite-blog-os", "anc-cite-notes-os"},
				TermIDs:   []string{"term-os-root"},
			},
			{
				ID:        "seg-json-omitzero",
				Order:     3,
				Title:     "encoding/json 的 omitzero 标签",
				Text:      omitzeroText,
				AnchorIDs: []string{"anc-term-omitzero", "anc-code-is-zero", "anc-code-omitempty", "anc-cite-notes-json"},
				TermIDs:   []string{"term-omitzero"},
			},
			{
				ID:        "seg-runtime-cleanup",
				Order:     4,
				Title:     "runtime.AddCleanup 清理机制",
				Text:      cleanupText,
				AnchorIDs: []string{"anc-term-add-cleanup", "anc-code-set-finalizer", "anc-cite-blog-runtime", "anc-cite-notes-runtime"},
				TermIDs:   []string{"term-add-cleanup"},
			},
			{
				ID:        "seg-testing-context",
				Order:     5,
				Title:     "testing 的上下文与工作目录",
				Text:      testingText,
				AnchorIDs: []string{"anc-code-t-context", "anc-code-b-context", "anc-code-chdir", "anc-cite-notes-testing"},
				TermIDs:   []string{"term-test-context"},
			},
		},
		Anchors: courseAnchors(),
		Terms:   terms,
	}
	lock, err := LockHash(c)
	if err != nil {
		panic(err)
	}
	c.LockSHA256 = lock
	return c
}

func blogSource(locator string) SourceRef {
	return SourceRef{
		Kind:    "url",
		Title:   "Go 1.24 is released! - The Go Programming Language",
		URL:     "https://go.dev/blog/go1.24",
		Locator: locator,
	}
}

func notesSource(anchor, locator string) SourceRef {
	return SourceRef{
		Kind:    "url",
		Title:   "Go 1.24 Release Notes",
		URL:     "https://go.dev/doc/go1.24",
		Anchor:  anchor,
		Locator: locator,
	}
}
