// Package service orchestrates ingestion, window recomputation, explanation
// runs, human confirmations and artifact/report generation. It is the
// application layer used by the CLI and by end-to-end tests.
package service

import (
	"fmt"
	"sort"
	"time"

	"attribution/internal/aggregate"
	"attribution/internal/artifacts"
	"attribution/internal/domain"
	"attribution/internal/mockdata"
	"attribution/internal/store"
)

const defaultMetric = "gmv"

// Service binds a ledger to its artifact directory.
type Service struct {
	DataDir string
	Store   *domain.Store
	Writer  *artifacts.Writer
	Now     func() time.Time
}

// New creates a service over an existing ledger and opens the artifact root.
func New(dataDir string, st *domain.Store) (*Service, error) {
	w, err := artifacts.New(dataDir)
	if err != nil {
		return nil, err
	}
	return &Service{DataDir: dataDir, Store: st, Writer: w, Now: time.Now}, nil
}

// Close releases the artifact root.
func (s *Service) Close() error { return s.Writer.Close() }

func (s *Service) persist() error {
	s.Store.UpdatedAt = s.Now()
	return store.Save(s.DataDir, s.Store)
}

// EnsureCatalog seeds reference baselines/calibers/evidence when the ledger
// is empty, so a standalone mock ingest is still fully interpretable.
func (s *Service) EnsureCatalog() {
	if len(s.Store.Calibers) == 0 {
		s.Store.Calibers = mockdata.Calibers()
	}
	if len(s.Store.Evidence) == 0 {
		s.Store.Evidence = mockdata.InitialEvidence()
	}
	if len(s.Store.Baselines) == 0 {
		s.Store.Baselines = mockdata.Baselines()
	}
}

// IngestResult reports one delivery and the snapshots it (re)computed.
type IngestResult struct {
	Delivery  domain.Delivery
	Snapshots []domain.Snapshot
}

// Ingest delivers a batch. Records are deduplicated by RecordID, so the same
// late batch can be fed repeatedly without duplicating facts. Accepted
// records trigger a recomputation of exactly the event-time windows they
// touch; every recomputation appends a new immutable snapshot.
func (s *Service) Ingest(batch domain.Batch, deliveredAt time.Time) (IngestResult, error) {
	s.EnsureCatalog()

	existingBatch := -1
	for i := range s.Store.Batches {
		if s.Store.Batches[i].BatchID == batch.BatchID {
			existingBatch = i
			break
		}
	}
	if existingBatch >= 0 {
		batch.Seq = s.Store.Batches[existingBatch].Seq
	} else {
		s.Store.Counters.BatchSeq++
		batch.Seq = s.Store.Counters.BatchSeq
		s.Store.Batches = append(s.Store.Batches, batch)
	}

	s.Store.Counters.DeliverySeq++
	delivery := domain.Delivery{
		DeliverySeq: s.Store.Counters.DeliverySeq,
		BatchID:     batch.BatchID,
		Kind:        batch.Kind,
		Source:      batch.Source,
		DeliveredAt: deliveredAt,
		SentRecords: len(batch.Records),
	}

	touched := map[string]bool{}
	for i, r := range batch.Records {
		if store.HasRecord(s.Store, r.RecordID) {
			delivery.DuplicateRecords++
			continue
		}
		r.BatchID = batch.BatchID
		r.SeqInBatch = i + 1
		s.Store.Records = append(s.Store.Records, r)
		delivery.AcceptedRecords++
		touched[windowOf(r.EventTime)] = true
	}

	for _, ev := range batch.Evidence {
		if _, ok := store.FindEvidence(s.Store, ev.EvidenceID); !ok {
			s.Store.Evidence = append(s.Store.Evidence, ev)
		}
	}

	s.Store.Deliveries = append(s.Store.Deliveries, delivery)
	if err := s.persist(); err != nil {
		return IngestResult{}, err
	}

	windows := make([]string, 0, len(touched))
	for w := range touched {
		windows = append(windows, w)
	}
	sort.Strings(windows)
	snaps := make([]domain.Snapshot, 0, len(windows))
	for _, w := range windows {
		sn, err := s.RecomputeWindow(w, defaultMetric, deliveredAt)
		if err != nil {
			return IngestResult{Delivery: delivery}, err
		}
		snaps = append(snaps, *sn)
	}
	return IngestResult{Delivery: delivery, Snapshots: snaps}, nil
}

// RecomputeWindow builds a fresh snapshot for one window from all records
// currently in the ledger. Old snapshots remain untouched.
func (s *Service) RecomputeWindow(windowID, metric string, computedAt time.Time) (*domain.Snapshot, error) {
	caliber := aggregate.ActiveCaliber(s.Store.Calibers, windowID, metric)
	agg := aggregate.Build(windowID, metric, caliber, s.Store.Records)

	s.Store.Counters.SnapshotSeq++
	sn := domain.Snapshot{
		SnapshotID: fmt.Sprintf("SNAP-%04d", s.Store.Counters.SnapshotSeq),
		Seq:        s.Store.Counters.SnapshotSeq,
		WindowID:   windowID,
		Metric:     metric,
		CaliberID:  caliber.ID,
		ComputedAt: computedAt,
		Agg:        agg,
	}
	s.Store.Snapshots = append(s.Store.Snapshots, sn)
	if err := s.Writer.WriteSnapshot(sn); err != nil {
		return nil, err
	}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return &sn, nil
}
