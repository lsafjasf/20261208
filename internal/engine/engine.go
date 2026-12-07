// Package engine orchestrates one analysis round: replay, aggregation,
// exclusion retention, re-inclusion on new evidence, hypothesis tracking and
// append-only versioned persistence.
package engine

import (
	"fmt"
	"time"

	"faultrca/internal/aggregate"
	"faultrca/internal/domain"
	"faultrca/internal/replay"
	"faultrca/internal/store"
)

// Config tunes an analysis run.
type Config struct {
	WindowSize     time.Duration
	LowSampleMin   int
	AnomalyMinHits int
	Now            time.Time
}

// Engine wires the store, aggregator and local mock replayer together.
type Engine struct {
	store    *store.Store
	replayer replay.Replayer
	cfg      Config
	now      func() time.Time
}

func New(st *store.Store, replayer replay.Replayer, cfg Config) *Engine {
	if cfg.WindowSize <= 0 {
		cfg.WindowSize = time.Hour
	}
	if cfg.LowSampleMin <= 0 {
		cfg.LowSampleMin = 3
	}
	if cfg.AnomalyMinHits <= 0 {
		cfg.AnomalyMinHits = 5
	}
	now := cfg.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return &Engine{
		store:    st,
		replayer: replayer,
		cfg:      cfg,
		now:      func() time.Time { return now },
	}
}

// SetNow pins the analysis clock, mainly used by the scripted demo and tests.
func (e *Engine) SetNow(t time.Time) {
	current := e.now()
	e.now = func() time.Time {
		if t.IsZero() {
			return current
		}
		return t.UTC()
	}
}

// Report is the result of a single analysis round.
type Report struct {
	Round      int
	Candidates []domain.Candidate
	Statuses   map[domain.CandidateKey]string
	Changes    []domain.HypothesisChange
	Replayed   []string
	Backfills  []domain.BackfillRecord
	Note       string
}

// RunRound ingests newly supplied logs, replays anomalous batches once,
// rebuilds candidates and persists an append-only analysis version.
func (e *Engine) RunRound(incoming []domain.LogRecord) (*Report, error) {
	st, err := e.store.Load()
	if err != nil {
		return nil, err
	}
	now := e.now()
	round := len(st.Versions) + 1

	ingested, late, err := e.ingest(st, incoming, round, now)
	if err != nil {
		return nil, err
	}

	replayedBatches, replayRecords, replayBackfills, err := e.replayAnomalies(st, round, now)
	if err != nil {
		return nil, err
	}
	allBackfills := append(late, replayBackfills...)
	replayIDs := map[string]bool{}
	for _, rec := range replayRecords {
		replayIDs[rec.ID] = true
	}

	backfillIDs := map[string]bool{}
	for _, bf := range allBackfills {
		backfillIDs[bf.RecordID] = true
	}

	agg := aggregate.New(aggregate.Config{WindowSize: e.cfg.WindowSize, Now: now})
	candidates := agg.Aggregate(ingested, backfillIDs)
	prevCounts := previousCounts(st)

	excluded := activeExclusions(st.Exclusions)
	statuses := map[domain.CandidateKey]string{}
	var changes []domain.HypothesisChange

	for i := range candidates {
		c := &candidates[i]
		exc, isExcluded := excluded[c.Key]

		// New evidence for a ruled-out combination re-opens it. The original
		// exclusion rationale is retained; only the stored record is closed.
		if isExcluded && prevCounts[c.Key] > 0 && c.Count > prevCounts[c.Key] {
			e.deactivateExclusion(st, c.Key, fmt.Sprintf(
				"evidence grew from %d to %d records in round %d",
				prevCounts[c.Key], c.Count, round), now)
			delete(excluded, c.Key)
			isExcluded = false
			c.ReIncluded = true
			c.Excluded = false
			statuses[c.Key] = domain.StatusReincluded
			changes = append(changes, domain.HypothesisChange{
				Round:      round,
				FaultCode:  c.Key.FaultCode,
				To:         c.Key,
				Reason:     "new evidence re-included a previously excluded combination",
				ObservedAt: now,
			})
		} else if isExcluded {
			c.Excluded = true
			c.ExclusionReason = exc.Reason
			statuses[c.Key] = domain.StatusExcluded
		}

		if c.Count < e.cfg.LowSampleMin {
			statuses[c.Key] = domain.StatusLowSample
			continue
		}
		if c.Backfilled && candidateOnlyFrom(*c, replayIDs) {
			statuses[c.Key] = domain.StatusReplayOnly
			continue
		}
	}

	assignHypotheses(candidates, statuses)
	changes = append(changes, detectHypothesisMoves(st, candidates, statuses, round, now)...)

	version := domain.AnalysisVersion{
		Version:      len(st.Versions) + 1,
		Round:        round,
		CreatedAt:    now.Truncate(time.Second),
		Candidates:   candidates,
		Changes:      changes,
		LowSampleMin: e.cfg.LowSampleMin,
	}
	st.Versions = append(st.Versions, version)
	st.Round = round

	if err := e.store.Save(st); err != nil {
		return nil, err
	}

	return &Report{
		Round:      round,
		Candidates: candidates,
		Statuses:   statuses,
		Changes:    changes,
		Replayed:   replayedBatches,
		Backfills:  allBackfills,
		Note:       note(len(replayRecords), len(late)),
	}, nil
}

// candidateOnlyFrom reports whether every underlying record is mock replay.
func candidateOnlyFrom(c domain.Candidate, ids map[string]bool) bool {
	for _, w := range c.Windows {
		for _, id := range w.RecordIDs {
			if !ids[id] {
				return false
			}
		}
	}
	return true
}

func note(replayCount, lateCount int) string {
	switch {
	case replayCount > 0 && lateCount > 0:
		return "round included mock replay and late-arriving evidence"
	case replayCount > 0:
		return "round included local mock replay for anomalous batch"
	case lateCount > 0:
		return "round included late-arriving backfilled evidence"
	default:
		return "standard aggregation round"
	}
}
