// Package matrix 构建对象、方法、样本、结论四要素对照矩阵。
// 同义维度经 mock 归一化后合并到同一单元；单元内结论方向冲突时
// 仅标记为未解决冲突，保留各文献原始结论与样本条件，不做均值化处理。
package matrix

import (
	"sort"

	"litcompare/internal/domain"
)

const (
	StatusConflict   = "conflict"
	StatusConsistent = "consistent"
	StatusSingle     = "single"
)

// Entry 是矩阵单元内来自单篇文献的一条证据，原样保留结论与样本条件。
type Entry struct {
	PaperID          string                  `json:"paper_id"`
	Title            string                  `json:"title"`
	EvidenceID       string                  `json:"evidence_id"`
	SnippetID        string                  `json:"snippet_id"`
	ObjectRaw        string                  `json:"object_raw"`
	MethodRaw        string                  `json:"method_raw"`
	MethodCanonical  string                  `json:"method_canonical"`
	Direction        string                  `json:"direction"`
	Effect           string                  `json:"effect"`
	Conclusion       string                  `json:"conclusion"`
	SampleConditions domain.SampleConditions `json:"sample_conditions"`
}

// Cell 是同一规范对象（研究问题）下的对照单元。
// 方法是单元内的对照维度：不同文献即使方法不同，只要对象同义就归入同一单元，
// 避免因方法写法或研究设计差异把相反结论拆平。
type Cell struct {
	Key               string   `json:"key"`
	ObjectCanonical   string   `json:"object_canonical"`
	ObjectRawVariants []string `json:"object_raw_variants"`
	MethodCanonicals  []string `json:"method_canonicals"`
	MethodRawVariants []string `json:"method_raw_variants"`
	Status            string   `json:"status"`
	Directions        []string `json:"directions"`
	Entries           []Entry  `json:"entries"`
}

// Matrix 是完整对照矩阵，单元按 key 排序保证输出稳定。
type Matrix struct {
	Cells []Cell `json:"cells"`
}

// NormalizedEvidence 关联一条证据与其 mock 归一化维度。
type NormalizedEvidence struct {
	Paper           domain.Paper
	Evidence        domain.Evidence
	ObjectCanonical string
	MethodCanonical string
}

// Build 依据归一化结果归并证据并判定冲突。
func Build(items []NormalizedEvidence) *Matrix {
	cellMap := make(map[string]*Cell)
	for _, item := range items {
		key := CellKey(item.ObjectCanonical)
		cell, ok := cellMap[key]
		if !ok {
			cell = &Cell{
				Key:             key,
				ObjectCanonical: item.ObjectCanonical,
			}
			cellMap[key] = cell
		}
		ev := item.Evidence
		cell.Entries = append(cell.Entries, Entry{
			PaperID:          item.Paper.PaperID,
			Title:            item.Paper.Title,
			EvidenceID:       ev.EvidenceID,
			SnippetID:        ev.SnippetID,
			ObjectRaw:        ev.ObjectRaw,
			MethodRaw:        ev.MethodRaw,
			MethodCanonical:  item.MethodCanonical,
			Direction:        ev.Direction,
			Effect:           ev.Effect,
			Conclusion:       ev.Conclusion,
			SampleConditions: ev.SampleConditions,
		})
	}

	matrix := &Matrix{}
	for _, cell := range cellMap {
		sort.Slice(cell.Entries, func(i, j int) bool {
			if cell.Entries[i].PaperID != cell.Entries[j].PaperID {
				return cell.Entries[i].PaperID < cell.Entries[j].PaperID
			}
			return cell.Entries[i].EvidenceID < cell.Entries[j].EvidenceID
		})
		cell.ObjectRawVariants = distinctRaws(cell.Entries, true)
		cell.MethodRawVariants = distinctRaws(cell.Entries, false)
		cell.MethodCanonicals = distinctMethodCanonicals(cell.Entries)
		cell.Directions = distinctDirections(cell.Entries)
		cell.Status = classify(cell.Entries, cell.Directions)
		matrix.Cells = append(matrix.Cells, *cell)
	}
	sort.Slice(matrix.Cells, func(i, j int) bool {
		return matrix.Cells[i].Key < matrix.Cells[j].Key
	})
	return matrix
}

// CellKey 生成对照单元的稳定标识，单元仅按规范研究对象归并。
func CellKey(objectCanonical string) string {
	return objectCanonical
}

// ConflictCells 只返回未解决冲突单元。
func (m *Matrix) ConflictCells() []Cell {
	var conflicts []Cell
	for _, cell := range m.Cells {
		if cell.Status == StatusConflict {
			conflicts = append(conflicts, cell)
		}
	}
	return conflicts
}

func classify(entries []Entry, directions []string) string {
	if len(entries) <= 1 {
		return StatusSingle
	}
	if len(directions) > 1 {
		return StatusConflict
	}
	return StatusConsistent
}

func distinctMethodCanonicals(entries []Entry) []string {
	seen := make(map[string]bool)
	var out []string
	for _, entry := range entries {
		if !seen[entry.MethodCanonical] {
			seen[entry.MethodCanonical] = true
			out = append(out, entry.MethodCanonical)
		}
	}
	sort.Strings(out)
	return out
}

func distinctDirections(entries []Entry) []string {
	seen := make(map[string]bool)
	var out []string
	for _, entry := range entries {
		if !seen[entry.Direction] {
			seen[entry.Direction] = true
			out = append(out, entry.Direction)
		}
	}
	sort.Strings(out)
	return out
}

func distinctRaws(entries []Entry, object bool) []string {
	seen := make(map[string]bool)
	var out []string
	for _, entry := range entries {
		raw := entry.MethodRaw
		if object {
			raw = entry.ObjectRaw
		}
		if !seen[raw] {
			seen[raw] = true
			out = append(out, raw)
		}
	}
	sort.Strings(out)
	return out
}
