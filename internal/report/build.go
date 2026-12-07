package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"drawingqa/internal/model"
	"drawingqa/internal/verify"
)

// Read 读回一份追溯报告。
func Read(path string) (Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Report{}, err
	}
	var r Report
	if err := json.Unmarshal(data, &r); err != nil {
		return Report{}, err
	}
	return r, nil
}

// Build 汇总判定、过滤行与修订坐标追溯。
func (b *Builder) Build(proj model.Project, verdicts []verify.QAVerdict) Report {
	r := Report{
		GeneratedAt:       time.Now().Format(time.RFC3339),
		Toolchain:         runtime.Version(),
		Project:           proj,
		DisciplineFilters: b.filters,
		QAVerdicts:        verdicts,
		CoordTrace:        []TraceRow{},
		TraceLog:          b.verifier.Events(),
	}
	for _, qv := range verdicts {
		r.Summary.Total++
		switch qv.Status {
		case verify.StatusValid:
			r.Summary.Valid++
		case verify.StatusStale:
			r.Summary.Stale++
		case verify.StatusInvalid:
			r.Summary.Invalid++
		}
		for _, cv := range qv.Citations {
			r.CoordTrace = append(r.CoordTrace, traceRow(qv.QA.ID, cv))
		}
	}
	return r
}

func traceRow(qaID string, cv verify.CitationVerdict) TraceRow {
	c := cv.Citation
	row := TraceRow{
		QAID:          qaID,
		Discipline:    c.Discipline,
		DrawingNo:     c.DrawingNo,
		CitedRevision: c.Revision,
		CitedCoord:    c.Coord,
		SimilarText:   cv.SimilarHits,
		Status:        cv.Status,
		Source:        cv.ReplayedFrom,
	}
	if cv.Matched != nil {
		row.CurrentRevision = cv.Matched.Revision
		coord := cv.Matched.Coord
		row.CurrentCoord = &coord
		row.Source = cv.Matched.Source.File
	}
	return row
}

// Write 以稳定缩进把报告写入 path（标准库 os + encoding/json）。
func Write(path string, r Report) error {
	data, err := model.Encode(r)
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("创建输出目录: %w", err)
		}
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("写报告: %w", err)
	}
	return nil
}
