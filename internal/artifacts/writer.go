// Package artifacts writes the separately saved JSON evidence files:
// immutable snapshots, per-run explanations, per-confirmation chains and
// before/after comparison bundles. All writes are confined to the data
// directory through a Go 1.24 os.Root.
package artifacts

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"attribution/internal/domain"
)

const (
	DirSnapshots     = "snapshots"
	DirExplanations  = "explanations"
	DirConfirmations = "confirmations"
	DirComparisons   = "comparisons"
)

// Writer writes JSON files beneath one data directory.
type Writer struct {
	root *os.Root
	dir  string
}

// New opens (and creates) the data directory and its four subdirectories.
func New(dir string) (*Writer, error) {
	for _, sub := range []string{DirSnapshots, DirExplanations, DirConfirmations, DirComparisons} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, fmt.Errorf("create %s: %w", sub, err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open artifact root: %w", err)
	}
	return &Writer{root: root, dir: dir}, nil
}

// Close releases the root handle.
func (w *Writer) Close() error { return w.root.Close() }

// WriteJSON writes an indented JSON document at rel through the Go 1.24
// os.Root handle, so every path stays confined to the data directory.
func (w *Writer) WriteJSON(rel string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", rel, err)
	}
	data = append(data, '\n')
	f, err := w.root.Create(rel)
	if err != nil {
		return fmt.Errorf("create %s: %w", rel, err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("write %s: %w", rel, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", rel, err)
	}
	return nil
}

// WriteSnapshot saves one immutable snapshot document.
func (w *Writer) WriteSnapshot(sn domain.Snapshot) error {
	return w.WriteJSON(filepath.Join(DirSnapshots, sn.SnapshotID+"_"+sn.WindowID+".json"), sn)
}

// WriteRun saves one explanation run document.
func (w *Writer) WriteRun(run domain.Run) error {
	return w.WriteJSON(filepath.Join(DirExplanations, run.RunID+"_"+run.WindowID+".json"), run)
}

// WriteConfirmation saves one confirmation evidence chain document.
func (w *Writer) WriteConfirmation(c domain.Confirmation) error {
	name := c.ConfirmationID + "_" + c.CaseID + ".json"
	return w.WriteJSON(filepath.Join(DirConfirmations, name), c)
}

// WriteComparison saves the side-by-side before/after bundle for a case.
func (w *Writer) WriteComparison(b domain.ComparisonBundle) error {
	return w.WriteJSON(filepath.Join(DirComparisons, b.Case.CaseID+"_before_after.json"), b)
}

// WriteReport writes the aggregated report outside the data root (typically
// artifacts/attribution_report.json).
func WriteReport(reportPath string, r domain.Report) error {
	if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := reportPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, reportPath)
}
