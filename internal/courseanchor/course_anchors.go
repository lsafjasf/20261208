package courseanchor

func courseAnchors() []Anchor {
	blogRelease := blogSource("Go team blog, 11 February 2025")
	notesIntro := notesSource("introduction", "Go 1.24 Release Notes · introduction")
	notesOS := notesSource("os", "Go 1.24 Release Notes · os")
	notesJSON := notesSource("encoding/json", "Go 1.24 Release Notes · encoding/json")
	notesRuntime := notesSource("runtime", "Go 1.24 Release Notes · runtime")
	notesTesting := notesSource("testing", "Go 1.24 Release Notes · testing")

	return []Anchor{
		numberAnchor("anc-release-version", "seg-release", "Go 版本号", "1.24", []string{"1.24"}, notesIntro),
		{
			ID: "anc-release-date", Kind: "number", SegmentID: "seg-release", Label: "Go 1.24 发布日期",
			Value: "2025-02-11", RequiredTokens: []string{"2025", "2", "11"},
			Source: blogRelease,
		},
		numberAnchor("anc-release-gap", "seg-release", "与 Go 1.23 的发布间隔", "6 months", []string{"6", "个月"}, notesIntro),
		citationAnchor("anc-cite-blog-release", "seg-release", "Go 博客发布公告", "[1]", blogRelease),
		citationAnchor("anc-cite-notes-release", "seg-release", "Go 1.24 发行说明", "[2]", notesIntro),
		termAnchor("anc-term-os-root", "seg-os-root", "术语 os.Root", "os.Root", notesOS),
		codeAnchor("anc-api-open-root", "seg-os-root", "打开受限根目录", "os.OpenRoot", []string{"os.OpenRoot"}, notesOS),
		codeAnchor("anc-api-root-methods", "seg-os-root", "Root 上的受限文件操作",
			"Root.Open / Root.Create / Root.Remove / Root.ReadFile",
			[]string{"Root.Open", "Root.Create", "Root.Remove", "Root.ReadFile"}, notesOS),
		citationAnchor("anc-cite-blog-os", "seg-os-root", "Go 博客：os.Root", "[1]", blogRelease),
		citationAnchor("anc-cite-notes-os", "seg-os-root", "发行说明：os", "[2]", notesOS),
		termAnchor("anc-term-omitzero", "seg-json-omitzero", "结构体标签 omitzero", "omitzero", notesJSON),
		codeAnchor("anc-code-is-zero", "seg-json-omitzero", "零值判断方法", "IsZero() bool", []string{"IsZero() bool"}, notesJSON),
		codeAnchor("anc-code-omitempty", "seg-json-omitzero", "旧标签 omitempty", "omitempty", []string{"omitempty"}, notesJSON),
		citationAnchor("anc-cite-notes-json", "seg-json-omitzero", "发行说明：encoding/json", "[2]", notesJSON),
		termAnchor("anc-term-add-cleanup", "seg-runtime-cleanup", "终结机制 runtime.AddCleanup", "runtime.AddCleanup", blogRelease),
		codeAnchor("anc-code-set-finalizer", "seg-runtime-cleanup", "旧终结机制 runtime.SetFinalizer",
			"runtime.SetFinalizer", []string{"runtime.SetFinalizer"}, blogRelease),
		citationAnchor("anc-cite-blog-runtime", "seg-runtime-cleanup", "Go 博客：清理机制", "[1]", blogRelease),
		citationAnchor("anc-cite-notes-runtime", "seg-runtime-cleanup", "发行说明：runtime", "[2]", notesRuntime),
		codeAnchor("anc-code-t-context", "seg-testing-context", "测试上下文 T.Context", "T.Context", []string{"T.Context"}, notesTesting),
		codeAnchor("anc-code-b-context", "seg-testing-context", "基准上下文 B.Context", "B.Context", []string{"B.Context"}, notesTesting),
		codeAnchor("anc-code-chdir", "seg-testing-context", "测试工作目录切换",
			"T.Chdir / B.Chdir", []string{"T.Chdir", "B.Chdir"}, notesTesting),
		citationAnchor("anc-cite-notes-testing", "seg-testing-context", "发行说明：testing", "[2]", notesTesting),
	}
}

func numberAnchor(id, segmentID, label, value string, tokens []string, source SourceRef) Anchor {
	return Anchor{
		ID: id, Kind: "number", SegmentID: segmentID, Label: label,
		Value: value, RequiredTokens: tokens, Source: source,
	}
}

func termAnchor(id, segmentID, label, value string, source SourceRef) Anchor {
	return Anchor{
		ID: id, Kind: "term", SegmentID: segmentID, Label: label,
		Value: value, RequiredTokens: []string{value}, Source: source,
	}
}

func codeAnchor(id, segmentID, label, value string, tokens []string, source SourceRef) Anchor {
	return Anchor{
		ID: id, Kind: "code", SegmentID: segmentID, Label: label,
		Value: value, RequiredTokens: tokens, Source: source,
	}
}

func citationAnchor(id, segmentID, label, marker string, source SourceRef) Anchor {
	return Anchor{
		ID: id, Kind: "citation", SegmentID: segmentID, Label: label,
		Value: "", Marker: marker, Source: source,
	}
}
