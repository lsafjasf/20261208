package coverchain

import "path/filepath"

// Run 加载本地 mock 工程、执行分析并写出四份 JSON 报告。
func Run(dataDir, outDir, generatedAt string) (*Bundle, []string, error) {
	absoluteData, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, nil, err
	}
	project, err := LoadProject(absoluteData)
	if err != nil {
		return nil, nil, err
	}
	bundle, err := Analyze(project, generatedAt)
	if err != nil {
		return nil, nil, err
	}
	written, err := WriteBundle(outDir, bundle)
	if err != nil {
		return bundle, nil, err
	}
	return bundle, written, nil
}
