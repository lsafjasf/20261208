// Package repair turns open quarantine items plus operator-provided fixes into
// a failed-only retry bundle. The retry file is a brand-new physical file:
// its rows receive fresh line numbers inside a new retry attempt, while the
// manifest keeps the immutable origin row reference (old row number + raw
// byte checksum) for traceability.
package repair

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/lsafjasf/20261208/internal/model"
	"github.com/lsafjasf/20261208/internal/rules"
	"github.com/lsafjasf/20261208/internal/validate"
)

// FixInstruction is one operator repair keyed by the ORIGINAL physical line
// number of the quarantined row.
type FixInstruction struct {
	OriginLineNo int
	Fields       []string // corrected values in batch header order
	SourceRef    string
}

// FixItem is the pinned old->new mapping for one repaired row.
type FixItem struct {
	OriginRowKey      string `json:"origin_row_key"`
	OriginAttemptID   string `json:"origin_attempt_id"`
	OriginLineNo      int    `json:"origin_line_no"`
	NewRowKey         string `json:"new_row_key"`
	NewAttemptID      string `json:"new_attempt_id"`
	NewLineNo         int    `json:"new_line_no"`
	NewSeq            int    `json:"new_seq"`
	PrimaryKeyBefore  string `json:"primary_key_before"`
	PrimaryKeyAfter   string `json:"primary_key_after"`
	RawSHA256         string `json:"raw_sha256"`
	FixedRecordSHA256 string `json:"fixed_record_sha256"`
	FixSource         string `json:"fix_source"`
	RetryOutcome      string `json:"retry_outcome,omitempty"`
	RetryRecordSHA    string `json:"retry_record_sha256,omitempty"`
}

// BuildParams inputs for Build.
type BuildParams struct {
	BatchID         string
	OriginAttemptID string
	Header          []string
	Rules           *rules.RuleSet
	Isolated        []model.IsolatedRecord
	Fixes           []FixInstruction
	PKExists        func(pk string) bool
	WritePath       string
	Now             func() time.Time
}

// Bundle is the generated failed-only retry bundle.
type Bundle struct {
	BatchID         string
	OriginAttemptID string
	RetryAttemptID  string
	Header          []string
	Bytes           []byte
	SHA256          string
	WritePath       string
	Items           []FixItem
	BuiltAt         time.Time
}

// ParseFixes reads a fixes CSV whose first column is origin_row followed by
// the batch header columns in the same order.
func ParseFixes(data []byte, header []string, sourceName string) ([]FixInstruction, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	all, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("repair: parse fixes csv: %w", err)
	}
	if len(all) == 0 {
		return nil, errors.New("repair: fixes csv is empty")
	}
	fixHeader := all[0]
	if len(fixHeader) == 0 || fixHeader[0] != "origin_row" {
		return nil, errors.New("repair: fixes csv must start with origin_row column")
	}
	valueCols := fixHeader[1:]
	if len(valueCols) != len(header) {
		return nil, fmt.Errorf("repair: fixes columns %v do not match batch header %v", valueCols, header)
	}
	for i, col := range header {
		if valueCols[i] != col {
			return nil, fmt.Errorf("repair: fixes column %q at position %d does not match batch column %q", valueCols[i], i+1, col)
		}
	}
	var fixes []FixInstruction
	for i, rec := range all[1:] {
		if len(rec) < len(fixHeader) {
			return nil, fmt.Errorf("repair: fixes record %d has %d fields, want %d", i+1, len(rec), len(fixHeader))
		}
		lineNo, err := strconv.Atoi(strings.TrimSpace(rec[0]))
		if err != nil || lineNo <= 1 {
			return nil, fmt.Errorf("repair: fixes record %d has invalid origin_row %q", i+1, rec[0])
		}
		fields := append([]string(nil), rec[1:]...)
		fixes = append(fixes, FixInstruction{
			OriginLineNo: lineNo,
			Fields:       fields,
			SourceRef:    fmt.Sprintf("%s#record-%d", sourceName, i+1),
		})
	}
	if len(fixes) == 0 {
		return nil, errors.New("repair: fixes csv contains no repair rows")
	}
	return fixes, nil
}

// Build validates the fixes against the pinned rule version, assigns fresh
// retry row numbers, renders retry.csv and returns the old->new mapping.
func Build(_ context.Context, p BuildParams) (*Bundle, error) {
	if p.BatchID == "" || p.OriginAttemptID == "" {
		return nil, errors.New("repair: batch id and origin attempt id required")
	}
	if p.Rules == nil {
		p.Rules = rules.DefaultV1()
	}
	now := time.Now
	if p.Now != nil {
		now = p.Now
	}

	byOriginLine := map[int]model.IsolatedRecord{}
	for _, item := range p.Isolated {
		if item.AttemptID == p.OriginAttemptID {
			byOriginLine[item.LineNo] = item
		}
	}

	var rows [][]string
	items := make([]FixItem, 0, len(p.Fixes))
	usedPK := map[string]int{}
	pkIdx := rules.Index(p.Header, p.Rules.PrimaryKey)

	for i, fix := range p.Fixes {
		origin, ok := byOriginLine[fix.OriginLineNo]
		if !ok {
			return nil, fmt.Errorf("repair: origin line %d is not an isolated row of attempt %s", fix.OriginLineNo, p.OriginAttemptID)
		}
		if origin.Status == model.StatusResolved {
			return nil, fmt.Errorf("repair: origin line %d already resolved by %s", fix.OriginLineNo, origin.ResolvedBy)
		}
		if origin.Decision != model.DecisionQuarantine {
			return nil, fmt.Errorf("repair: origin line %d has decision %s, only quarantined rows are retried", fix.OriginLineNo, origin.Decision)
		}
		if len(fix.Fields) != len(p.Header) {
			return nil, fmt.Errorf("repair: origin line %d has %d values, header has %d", fix.OriginLineNo, len(fix.Fields), len(p.Header))
		}
		joined := []byte(strings.Join(fix.Fields, ","))
		if issues := validate.Check(p.Header, fix.Fields, joined, "", p.Rules); len(issues) > 0 {
			return nil, fmt.Errorf("repair: fixed row for origin line %d fails rules %s: %s",
				fix.OriginLineNo, p.Rules.Version, issues[0].Message)
		}
		pkAfter := strings.TrimSpace(fix.Fields[pkIdx])
		if p.PKExists != nil && p.PKExists(pkAfter) {
			return nil, fmt.Errorf("repair: fixed primary key %q already exists in store; assign a new key", pkAfter)
		}
		if prev, dup := usedPK[pkAfter]; dup {
			return nil, fmt.Errorf("repair: fixed primary key %q duplicated between fixes for origin lines %d and %d",
				pkAfter, p.Fixes[prev].OriginLineNo, fix.OriginLineNo)
		}
		usedPK[pkAfter] = i

		rows = append(rows, append([]string(nil), fix.Fields...))
		items = append(items, FixItem{
			OriginRowKey:      origin.RowKey,
			OriginAttemptID:   p.OriginAttemptID,
			OriginLineNo:      fix.OriginLineNo,
			NewLineNo:         i + 2, // header is physical line 1
			NewSeq:            i + 1,
			PrimaryKeyBefore:  origin.PrimaryKey,
			PrimaryKeyAfter:   pkAfter,
			RawSHA256:         origin.RawSHA256,
			FixedRecordSHA256: model.RecordSHA256(p.Header, fix.Fields),
			FixSource:         fix.SourceRef,
		})
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(p.Header); err != nil {
		return nil, fmt.Errorf("repair: write retry header: %w", err)
	}
	if err := w.WriteAll(rows); err != nil {
		return nil, fmt.Errorf("repair: write retry rows: %w", err)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("repair: flush retry csv: %w", err)
	}
	retryBytes := buf.Bytes()
	retrySHA := model.SHA256Hex(retryBytes)
	retryAttemptID := fmt.Sprintf("%s-%s", model.PurposeRetry, retrySHA[:12])

	for i := range items {
		items[i].NewAttemptID = retryAttemptID
		items[i].NewRowKey = model.RowKey(p.BatchID, retryAttemptID, items[i].NewLineNo)
	}

	bundle := &Bundle{
		BatchID:         p.BatchID,
		OriginAttemptID: p.OriginAttemptID,
		RetryAttemptID:  retryAttemptID,
		Header:          append([]string(nil), p.Header...),
		Bytes:           retryBytes,
		SHA256:          retrySHA,
		WritePath:       p.WritePath,
		Items:           items,
		BuiltAt:         now(),
	}
	if p.WritePath != "" {
		if err := os.MkdirAll(filepath.Dir(p.WritePath), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(p.WritePath, retryBytes, 0o644); err != nil {
			return nil, fmt.Errorf("repair: write retry file: %w", err)
		}
	}
	return bundle, nil
}

// ReadFixesFile loads and parses a fixes CSV from disk.
func ReadFixesFile(path string, header []string) ([]FixInstruction, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseFixes(data, header, filepath.Base(path))
}
