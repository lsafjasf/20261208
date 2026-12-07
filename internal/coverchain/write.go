package coverchain

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// OutputFile 描述一个要写出的 JSON 产物。
type OutputFile struct {
	Name string
	Doc  any
}

// WriteBundle 把四份报告以 2 空格缩进、默认 HTML 转义写入 outDir。
// Go 的 json.MarshalIndent 会把 "->" 转义成 "\u003e"，与既有报告口径一致。
func WriteBundle(outDir string, bundle *Bundle) ([]string, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建输出目录 %s 失败: %w", outDir, err)
	}
	files := []OutputFile{
		{Name: "link_checks.json", Doc: bundle.LinkChecks},
		{Name: "withdrawal_chains.json", Doc: bundle.WithdrawalChains},
		{Name: "exemptions.json", Doc: bundle.Exemptions},
		{Name: "coverage_report.json", Doc: bundle.Coverage},
	}
	written := make([]string, 0, len(files))
	for _, file := range files {
		raw, err := json.MarshalIndent(file.Doc, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("序列化 %s 失败: %w", file.Name, err)
		}
		raw = append(raw, '\n')
		target := filepath.Join(outDir, file.Name)
		if err := os.WriteFile(target, raw, 0o644); err != nil {
			return nil, fmt.Errorf("写入 %s 失败: %w", target, err)
		}
		written = append(written, target)
	}
	return written, nil
}

// HasErrorFindings 判断报告中是否存在 error 级发现，供 -strict 使用。
func HasErrorFindings(bundle *Bundle) bool {
	for _, finding := range bundle.Findings {
		if finding.Severity == "error" {
			return true
		}
	}
	return false
}
