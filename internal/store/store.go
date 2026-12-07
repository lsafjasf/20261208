// Package store persists the attribution ledger as JSON and provides the
// monotonic ID sequences plus lookup helpers.
package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"attribution/internal/domain"
)

const FileName = "store.json"

// New returns an empty ledger anchored at the given creation time.
func New(now time.Time) *domain.Store {
	return &domain.Store{
		SchemaVersion: 1,
		CreatedAt:     now,
		UpdatedAt:     now,
		Baselines:     map[string]float64{},
		Batches:       []domain.Batch{},
		Deliveries:    []domain.Delivery{},
		Records:       []domain.Record{},
		Calibers:      []domain.Caliber{},
		Evidence:      []domain.Evidence{},
		Snapshots:     []domain.Snapshot{},
		Runs:          []domain.Run{},
		Confirmations: []domain.Confirmation{},
		Cases:         []domain.Case{},
	}
}

// Load reads store.json from dir. A missing file is an error; callers that
// bootstrap a fresh demo use New instead.
func Load(dir string) (*domain.Store, error) {
	data, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", FileName, err)
	}
	s := New(time.Time{})
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("parse %s: %w", FileName, err)
	}
	if s.Baselines == nil {
		s.Baselines = map[string]float64{}
	}
	return s, nil
}

// Save atomically writes store.json inside dir via temp file + rename.
func Save(dir string, s *domain.Store) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp := FileName + ".tmp"
	tmpPath := filepath.Join(dir, tmp)
	finalPath := filepath.Join(dir, FileName)
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return fmt.Errorf("write temp store: %w", err)
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return fmt.Errorf("atomic rename store: %w", err)
	}
	return nil
}

// NextBatchID consumes the batch sequence.
func NextBatchID(s *domain.Store) (string, int) {
	s.Counters.BatchSeq++
	return fmt.Sprintf("B-%04d", s.Counters.BatchSeq), s.Counters.BatchSeq
}

// NextDeliverySeq consumes the delivery sequence.
func NextDeliverySeq(s *domain.Store) int {
	s.Counters.DeliverySeq++
	return s.Counters.DeliverySeq
}

// NextSnapshotID consumes the snapshot sequence.
func NextSnapshotID(s *domain.Store) (string, int) {
	s.Counters.SnapshotSeq++
	return fmt.Sprintf("SNAP-%04d", s.Counters.SnapshotSeq), s.Counters.SnapshotSeq
}

// NextRunID consumes the run sequence.
func NextRunID(s *domain.Store) (string, int) {
	s.Counters.RunSeq++
	return fmt.Sprintf("RUN-%04d", s.Counters.RunSeq), s.Counters.RunSeq
}

// NextConfirmationID consumes the confirmation sequence.
func NextConfirmationID(s *domain.Store) (string, int) {
	s.Counters.ConfirmationSeq++
	return fmt.Sprintf("CONF-%04d", s.Counters.ConfirmationSeq), s.Counters.ConfirmationSeq
}

// NextCaseSeq consumes the case sequence.
func NextCaseSeq(s *domain.Store) int {
	s.Counters.CaseSeq++
	return s.Counters.CaseSeq
}

// FindCase returns the case for a window+metric.
func FindCase(s *domain.Store, caseID string) *domain.Case {
	for i := range s.Cases {
		if s.Cases[i].CaseID == caseID {
			return &s.Cases[i]
		}
	}
	return nil
}

// FindRun returns a run by id.
func FindRun(s *domain.Store, runID string) *domain.Run {
	for i := range s.Runs {
		if s.Runs[i].RunID == runID {
			return &s.Runs[i]
		}
	}
	return nil
}

// LatestRunForCase returns the most recent run referenced by a case's
// current run id, falling back to the last run for the same window.
func LatestRunForCase(s *domain.Store, c *domain.Case) *domain.Run {
	if r := FindRun(s, c.CurrentRunID); r != nil {
		return r
	}
	var latest *domain.Run
	for i := range s.Runs {
		if s.Runs[i].WindowID == c.WindowID && s.Runs[i].Metric == c.Metric {
			latest = &s.Runs[i]
		}
	}
	return latest
}

// FindSnapshot returns a snapshot by id.
func FindSnapshot(s *domain.Store, snapshotID string) *domain.Snapshot {
	for i := range s.Snapshots {
		if s.Snapshots[i].SnapshotID == snapshotID {
			return &s.Snapshots[i]
		}
	}
	return nil
}

// LatestSnapshotForWindow returns the highest-seq snapshot for a window.
func LatestSnapshotForWindow(s *domain.Store, windowID, metric string) *domain.Snapshot {
	var latest *domain.Snapshot
	for i := range s.Snapshots {
		sn := &s.Snapshots[i]
		if sn.WindowID == windowID && sn.Metric == metric {
			if latest == nil || sn.Seq > latest.Seq {
				latest = sn
			}
		}
	}
	return latest
}

// HasRecord reports whether a record id already exists in the ledger.
func HasRecord(s *domain.Store, recordID string) bool {
	for _, r := range s.Records {
		if r.RecordID == recordID {
			return true
		}
	}
	return false
}

// FindEvidence returns evidence by id.
func FindEvidence(s *domain.Store, evidenceID string) (domain.Evidence, bool) {
	for _, e := range s.Evidence {
		if e.EvidenceID == evidenceID {
			return e, true
		}
	}
	return domain.Evidence{}, false
}

// PreviousConfirmationForCase returns the newest confirmation id for a case.
func PreviousConfirmationForCase(s *domain.Store, caseID string) string {
	var prev string
	for _, c := range s.Confirmations {
		if c.CaseID == caseID {
			prev = c.ConfirmationID
		}
	}
	return prev
}
