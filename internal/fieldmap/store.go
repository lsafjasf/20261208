package fieldmap

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// DefaultLedgerPath is the repository-local persistent ledger location.
const DefaultLedgerPath = "artifacts/field_mapping_ledger.json"

// LoadLedger reads a ledger from JSON. A missing file is returned as an
// os.ErrNotExist-wrapped error so callers can initialize a new workspace.
func LoadLedger(path string) (*Ledger, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var ledger Ledger
	if err := json.Unmarshal(data, &ledger); err != nil {
		return nil, fmt.Errorf("parse ledger %s: %w", path, err)
	}
	if ledger.Format != LedgerFormat {
		return nil, fmt.Errorf("unexpected ledger format %q", ledger.Format)
	}
	if ledger.Candidates == nil {
		ledger.Candidates = []Candidate{}
	}
	if ledger.Mappings == nil {
		ledger.Mappings = []Mapping{}
	}
	if ledger.Routes == nil {
		ledger.Routes = []MetricRoute{}
	}
	if ledger.QueryAudit == nil {
		ledger.QueryAudit = []QueryAudit{}
	}
	return &ledger, nil
}

// SaveLedger atomically writes the ledger as indented JSON.
func SaveLedger(ledger *Ledger, path string) error {
	if ledger == nil {
		return errors.New("cannot save nil ledger")
	}
	if path == "" {
		path = DefaultLedgerPath
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, fs.ModePerm); err != nil {
		return fmt.Errorf("create ledger directory: %w", err)
	}

	data, err := json.MarshalIndent(ledger, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal ledger: %w", err)
	}
	data = append(data, '\n')

	temp, err := os.CreateTemp(dir, ".fieldmap-ledger-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary ledger: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o644); err != nil {
		_ = temp.Close()
		return fmt.Errorf("set ledger permissions: %w", err)
	}

	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return fmt.Errorf("write temporary ledger: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("sync temporary ledger: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temporary ledger: %w", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		return fmt.Errorf("replace ledger %s: %w", path, err)
	}
	return nil
}

// WriteReport writes any JSON-serializable report with stable indentation.
func WriteReport(path string, report any) error {
	if path == "" {
		return errors.New("report path is empty")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, fs.ModePerm); err != nil {
		return fmt.Errorf("create report directory: %w", err)
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal report: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write report %s: %w", path, err)
	}
	return nil
}
