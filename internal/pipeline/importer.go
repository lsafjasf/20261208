// Package pipeline implements the batch import pipeline: raw-line parsing,
// encoding conversion, rule-version classification, per-row commit and
// quarantine with original-byte evidence, plus submission idempotency.
package pipeline

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/lsafjasf/20261208/internal/csvx"
	"github.com/lsafjasf/20261208/internal/encodingx"
	"github.com/lsafjasf/20261208/internal/model"
	"github.com/lsafjasf/20261208/internal/rules"
	"github.com/lsafjasf/20261208/internal/store"
	"github.com/lsafjasf/20261208/internal/validate"
)

// Request describes one import or failed-only retry submission.
type Request struct {
	BatchID     string
	SubmitKey   string // optional; defaults to batch/purpose/source-sha
	Purpose     model.AttemptPurpose
	SourcePath  string // read from disk when SourceBytes is empty
	SourceBytes []byte
	SourceName  string
	Rules       *rules.RuleSet
	Store       store.Store
	EvidenceDir string // if set, isolated raw lines are written here
	Now         func() time.Time
}

// Importer runs submissions against a Store.
type Importer struct {
	Store store.Store
	Locks *store.KeyLocker
	Now   func() time.Time
}

// NewImporter wires an importer with a store and a per-key lock set.
func NewImporter(st store.Store) *Importer {
	return &Importer{Store: st, Locks: &store.KeyLocker{}, Now: time.Now}
}

// Run executes one submission. The second return value is true when the
// SubmitKey already had a completed result and the stored result was replayed
// without touching the ingestion indexes.
func (im *Importer) Run(ctx context.Context, req Request) (*model.BatchResult, bool, error) {
	now := req.Now
	if now == nil {
		now = im.Now
	}
	if now == nil {
		now = time.Now
	}
	if req.BatchID == "" {
		return nil, false, errors.New("pipeline: batch id is required")
	}
	if req.Rules == nil {
		req.Rules = rules.DefaultV1()
	}
	if req.Store == nil {
		return nil, false, errors.New("pipeline: store is required")
	}
	if req.Purpose == "" {
		req.Purpose = model.PurposeImport
	}

	source, err := im.loadSource(req)
	if err != nil {
		return nil, false, err
	}
	sourceSHA := model.SHA256Hex(source)
	submitKey := req.SubmitKey
	if submitKey == "" {
		submitKey = fmt.Sprintf("%s|%s|%s", req.BatchID, req.Purpose, sourceSHA[:16])
	}

	unlock := im.Locks.Lock(submitKey)
	defer unlock()

	// Durable submission ledger: a repeated submission (even from another
	// process) replays the pinned result and creates no second ingestion.
	if prior, ok := req.Store.GetSubmission(submitKey); ok && prior.Result != nil {
		return prior.Result, true, nil
	}

	header, rawRows, err := csvx.ReadRawLines(source)
	if err != nil {
		return nil, false, fmt.Errorf("pipeline: read csv: %w", err)
	}
	attemptID := fmt.Sprintf("%s-%s", req.Purpose, sourceSHA[:12])
	started := now()
	result := &model.BatchResult{
		BatchID:      req.BatchID,
		SubmitKey:    submitKey,
		AttemptID:    attemptID,
		Purpose:      req.Purpose,
		RuleVersion:  req.Rules.Version,
		Header:       header,
		SourceName:   req.SourceName,
		SourceSHA256: sourceSHA,
		TotalRows:    len(rawRows),
		RowResults:   make([]model.RowResult, 0, len(rawRows)),
		StartedAt:    started,
	}

	for _, raw := range rawRows {
		if err := ctx.Err(); err != nil {
			return result, false, err
		}
		rr := model.RowResult{
			RowKey:    model.RowKey(req.BatchID, attemptID, raw.LineNo),
			BatchID:   req.BatchID,
			AttemptID: attemptID,
			Purpose:   req.Purpose,
			LineNo:    raw.LineNo,
			Seq:       raw.Seq,
		}

		issues := validate.Check(header, raw.Fields, raw.Raw, raw.ParseErr, req.Rules)
		if len(issues) > 0 {
			if err := im.isolateRow(req, raw, header, &rr, issues, now()); err != nil {
				return result, false, err
			}
			result.RowResults = append(result.RowResults, rr)
			continue
		}

		pkIdx := rules.Index(header, req.Rules.PrimaryKey)
		pk := ""
		if pkIdx >= 0 && pkIdx < len(raw.Fields) {
			pk = raw.Fields[pkIdx]
		}
		rec := model.CommittedRecord{
			RowKey:       rr.RowKey,
			BatchID:      req.BatchID,
			AttemptID:    attemptID,
			PrimaryKey:   pk,
			Fields:       make(map[string]string, len(header)),
			RecordSHA256: model.RecordSHA256(header, raw.Fields),
			CommittedAt:  now(),
		}
		for i, col := range header {
			if i < len(raw.Fields) {
				rec.Fields[col] = raw.Fields[i]
			}
		}

		err := req.Store.CommitRecord(ctx, rec)
		if errors.Is(err, store.ErrDuplicatePK) {
			dupIssues := []model.Issue{{
				Kind:    model.IssueDuplicatePK,
				Field:   req.Rules.PrimaryKey,
				Message: fmt.Sprintf("primary key %q already committed by an earlier row", pk),
			}}
			if err := im.isolateRow(req, raw, header, &rr, dupIssues, now()); err != nil {
				return result, false, err
			}
			result.RowResults = append(result.RowResults, rr)
			continue
		}
		if err != nil {
			return result, false, fmt.Errorf("pipeline: commit row line %d: %w", raw.LineNo, err)
		}

		rr.PrimaryKey = pk
		rr.Outcome = model.OutcomeCommitted
		rr.RecordSHA256 = rec.RecordSHA256
		result.RowResults = append(result.RowResults, rr)
	}

	result.FinishedAt = now()
	recount(result)
	if err := req.Store.PutSubmission(model.SubmissionRecord{
		SubmitKey:    submitKey,
		BatchID:      req.BatchID,
		AttemptID:    attemptID,
		Purpose:      req.Purpose,
		SourceSHA256: sourceSHA,
		RuleVersion:  req.Rules.Version,
		Result:       result,
		CreatedAt:    now(),
	}); err != nil {
		return result, false, fmt.Errorf("pipeline: write submission ledger: %w", err)
	}
	return result, false, nil
}

func (im *Importer) loadSource(req Request) ([]byte, error) {
	if len(req.SourceBytes) > 0 {
		return append([]byte(nil), req.SourceBytes...), nil
	}
	if req.SourcePath == "" {
		return nil, errors.New("pipeline: source path or bytes required")
	}
	data, err := os.ReadFile(req.SourcePath)
	if err != nil {
		return nil, fmt.Errorf("pipeline: read source %s: %w", req.SourcePath, err)
	}
	if req.SourceName == "" {
		req.SourceName = filepath.Base(req.SourcePath)
	}
	return data, nil
}

// isolateRow persists the immutable raw evidence and the isolated record,
// then fills the row result according to the rule decision. Counters are
// derived from the final row outcomes by recount.
func (im *Importer) isolateRow(req Request, raw model.RawRow, header []string, rr *model.RowResult, issues []model.Issue, at time.Time) error {
	primary, _ := validate.PrimaryIssue(issues)
	decision := req.Rules.Decision(primary.Kind)
	rawSHA := model.SHA256Hex(raw.Raw)

	evidenceRel := ""
	if req.EvidenceDir != "" {
		dir := filepath.Join(req.EvidenceDir, req.BatchID, rr.AttemptID)
		name := fmt.Sprintf("row-L%d-%s.raw", raw.LineNo, rawSHA[:12])
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("pipeline: create evidence dir: %w", err)
		}
		if err := os.WriteFile(path, raw.Raw, 0o644); err != nil {
			return fmt.Errorf("pipeline: write raw evidence: %w", err)
		}
		evidenceRel = path
	}

	pk := ""
	pkIdx := rules.Index(header, req.Rules.PrimaryKey)
	if pkIdx >= 0 && pkIdx < len(raw.Fields) {
		pk = raw.Fields[pkIdx]
	}
	item := model.IsolatedRecord{
		RowKey:       rr.RowKey,
		BatchID:      req.BatchID,
		AttemptID:    rr.AttemptID,
		RuleVersion:  req.Rules.Version,
		LineNo:       raw.LineNo,
		Seq:          raw.Seq,
		PrimaryKey:   pk,
		Decision:     decision,
		Issues:       issues,
		Raw:          append([]byte(nil), raw.Raw...),
		RawBase64:    base64.StdEncoding.EncodeToString(raw.Raw),
		RawSHA256:    rawSHA,
		EvidencePath: evidenceRel,
		Preview:      encodingx.LossyPreview(raw.Raw),
		Status:       model.StatusOpen,
		CreatedAt:    at,
	}
	if err := req.Store.SaveIsolated(item); err != nil {
		return fmt.Errorf("pipeline: save isolated row: %w", err)
	}

	rr.Issues = issues
	rr.PrimaryKey = pk
	rr.RawSHA256 = rawSHA
	rr.EvidencePath = evidenceRel
	if decision == model.DecisionQuarantine {
		rr.Outcome = model.OutcomeQuarantined
	} else {
		rr.Outcome = model.OutcomeRejected
	}
	return nil
}
