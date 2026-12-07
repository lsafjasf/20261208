// Package pipeline 编排样例抽取、mock 比对、矩阵构建与结果落盘。
package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"litcompare/internal/domain"
	"litcompare/internal/matrix"
	"litcompare/internal/mock"
)

// LoadPapers 读取目录下全部 *.json 论文文件并按 paper_id 排序。
func LoadPapers(dir string) ([]domain.Paper, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("读取论文目录 %s: %w", dir, err)
	}
	var papers []domain.Paper
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		var paper domain.Paper
		if err := json.Unmarshal(data, &paper); err != nil {
			return nil, fmt.Errorf("解析论文 %s: %w", entry.Name(), err)
		}
		if err := validate(paper); err != nil {
			return nil, fmt.Errorf("论文 %s 校验失败: %w", entry.Name(), err)
		}
		papers = append(papers, paper)
	}
	sort.Slice(papers, func(i, j int) bool {
		return papers[i].PaperID < papers[j].PaperID
	})
	if len(papers) == 0 {
		return nil, fmt.Errorf("目录 %s 下没有论文 JSON", dir)
	}
	return papers, nil
}

func validate(paper domain.Paper) error {
	if paper.PaperID == "" {
		return fmt.Errorf("缺少 paper_id")
	}
	if len(paper.Evidence) == 0 {
		return fmt.Errorf("论文 %s 没有证据条目", paper.PaperID)
	}
	snippets := make(map[string]bool, len(paper.Snippets))
	for _, snippet := range paper.Snippets {
		snippets[snippet.SnippetID] = true
	}
	for _, ev := range paper.Evidence {
		if ev.EvidenceID == "" || ev.ObjectRaw == "" || ev.MethodRaw == "" {
			return fmt.Errorf("存在字段不完整的证据")
		}
		if !snippets[ev.SnippetID] {
			return fmt.Errorf("证据 %s 引用了不存在的片段 %s", ev.EvidenceID, ev.SnippetID)
		}
		switch ev.Direction {
		case domain.DirectionPositive, domain.DirectionNegative,
			domain.DirectionNeutral, domain.DirectionUnknown:
		default:
			return fmt.Errorf("证据 %s 的方向 %q 非法", ev.EvidenceID, ev.Direction)
		}
	}
	return nil
}

// Normalize 逐篇抽取样例交给 mock 比对，返回矩阵输入与按论文索引的比对结果。
func Normalize(ctx context.Context, client *mock.Client, papers []domain.Paper) ([]matrix.NormalizedEvidence,
	map[string]map[string]mock.CompareResult, error) {
	var items []matrix.NormalizedEvidence
	resultsByPaper := make(map[string]map[string]mock.CompareResult, len(papers))
	for _, paper := range papers {
		results, err := client.ComparePaper(ctx, paper)
		if err != nil {
			return nil, nil, err
		}
		resultsByPaper[paper.PaperID] = results
		for _, ev := range paper.Evidence {
			result, ok := results[ev.EvidenceID]
			if !ok {
				return nil, nil, fmt.Errorf("mock 未返回证据 %s 的比对结果", ev.EvidenceID)
			}
			items = append(items, matrix.NormalizedEvidence{
				Paper:           paper,
				Evidence:        ev,
				ObjectCanonical: result.ObjectCanonical,
				MethodCanonical: result.MethodCanonical,
			})
		}
	}
	return items, resultsByPaper, nil
}
