package pipeline

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"litcompare/internal/domain"
	"litcompare/internal/matrix"
	"litcompare/internal/mock"
)

var unsafeFileChars = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// WriteOutputs 输出矩阵、按论文分别保留的 JSON 以及分歧综述。
func WriteOutputs(outDir string, papers []domain.Paper,
	resultsByPaper map[string]map[string]mock.CompareResult, m *matrix.Matrix) (string, error) {
	paperDir := filepath.Join(outDir, "papers")
	if err := os.MkdirAll(paperDir, 0o755); err != nil {
		return "", err
	}

	conflictKeys := make(map[string]bool)
	for _, cell := range m.ConflictCells() {
		conflictKeys[cell.Key] = true
	}

	if err := writeJSONIndent(filepath.Join(outDir, "matrix.json"), m); err != nil {
		return "", err
	}
	for _, paper := range papers {
		if err := writePaperReport(paperDir, paper, resultsByPaper[paper.PaperID], conflictKeys); err != nil {
			return "", err
		}
	}
	reviewPath := filepath.Join(outDir, "review.md")
	if err := os.WriteFile(reviewPath, []byte(BuildReview(m)), 0o644); err != nil {
		return "", err
	}
	return reviewPath, nil
}

func writePaperReport(dir string, paper domain.Paper,
	results map[string]mock.CompareResult, conflictKeys map[string]bool) error {
	snippetText := make(map[string]string, len(paper.Snippets))
	for _, snippet := range paper.Snippets {
		snippetText[snippet.SnippetID] = snippet.Text
	}
	report := domain.PaperReport{
		PaperID:  paper.PaperID,
		Title:    paper.Title,
		Authors:  paper.Authors,
		Year:     paper.Year,
		Snippets: paper.Snippets,
	}
	for _, ev := range paper.Evidence {
		result := results[ev.EvidenceID]
		cellKey := matrix.CellKey(result.ObjectCanonical)
		if conflictKeys[cellKey] {
			report.ConflictCellKeys = append(report.ConflictCellKeys, cellKey)
		}
		report.Records = append(report.Records, domain.EvidenceRecord{
			PaperID:          paper.PaperID,
			Title:            paper.Title,
			EvidenceID:       ev.EvidenceID,
			SnippetID:        ev.SnippetID,
			SnippetText:      snippetText[ev.SnippetID],
			ObjectRaw:        ev.ObjectRaw,
			MethodRaw:        ev.MethodRaw,
			ObjectCanonical:  result.ObjectCanonical,
			MethodCanonical:  result.MethodCanonical,
			Direction:        ev.Direction,
			Effect:           ev.Effect,
			Conclusion:       ev.Conclusion,
			SampleConditions: ev.SampleConditions,
		})
	}
	name := safeFileName(paper.PaperID) + ".json"
	return writeJSONIndent(filepath.Join(dir, name), report)
}

func writeJSONIndent(path string, v any) error {
	var buf strings.Builder
	encoder := json.NewEncoder(&buf)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(v); err != nil {
		return err
	}
	data := []byte(buf.String())
	return os.WriteFile(path, data, 0o644)
}

func safeFileName(name string) string {
	return unsafeFileChars.ReplaceAllString(strings.TrimSpace(name), "_")
}

// BuildReview 只渲染未解决冲突单元；不生成均值或一致性结论。
func BuildReview(m *matrix.Matrix) string {
	conflicts := m.ConflictCells()
	var b strings.Builder
	b.WriteString("# 文献对照分歧综述\n\n")
	b.WriteString(fmt.Sprintf("> 规则：同义维度经 mock 归一化后合并；方向不一致的单元标记为未解决冲突，" +
		"仅并列保留各文献原结论与样本条件，不做均值化或一致性推断。\n\n"))
	if len(conflicts) == 0 {
		b.WriteString("未发现未解决冲突单元。\n")
		return b.String()
	}
	b.WriteString(fmt.Sprintf("未解决冲突单元：%d 个（一致与单一结论单元见 matrix.json，本综述不予合并表述）。\n\n",
		len(conflicts)))
	for idx, cell := range conflicts {
		b.WriteString(fmt.Sprintf("## 冲突 %d：%s\n\n", idx+1, cell.ObjectCanonical))
		b.WriteString(fmt.Sprintf("- 单元键：`%s`\n", cell.Key))
		b.WriteString(fmt.Sprintf("- 对象同义写法：%s\n", strings.Join(cell.ObjectRawVariants, "、")))
		b.WriteString(fmt.Sprintf("- 涉及方法（规范名）：%s\n", strings.Join(cell.MethodCanonicals, "、")))
		b.WriteString(fmt.Sprintf("- 方法同义写法：%s\n", strings.Join(cell.MethodRawVariants, "、")))
		b.WriteString(fmt.Sprintf("- 冲突方向：%s\n\n", strings.Join(cell.Directions, " vs ")))
		b.WriteString("| 论文 | 方法（原文） | 方向 | 原结论 | 效应 | 样本量 | 人群 | 干预 | 周期 | 对照 | 测量指标 |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
		for _, entry := range cell.Entries {
			sc := entry.SampleConditions
			b.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s | %d | %s | %s | %s | %s | %s |\n",
				entry.PaperID, escapeCell(entry.MethodRaw), entry.Direction,
				escapeCell(entry.Conclusion), escapeCell(entry.Effect),
				sc.N, escapeCell(sc.Population), escapeCell(sc.Intervention),
				sc.Duration, escapeCell(sc.Control), escapeCell(strings.Join(sc.Measures, "、"))))
		}
		b.WriteString("\n分歧处理：保留上述各文献原结论及样本条件，综述仅展示分歧，" +
			"不自动取均值、不生成统一答案。\n\n")
	}
	return b.String()
}

func escapeCell(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	return strings.ReplaceAll(s, "\n", " ")
}
