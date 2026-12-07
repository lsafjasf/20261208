package service

import (
	"fmt"
	"time"

	"attribution/internal/aggregate"
	"attribution/internal/artifacts"
	"attribution/internal/domain"
	"attribution/internal/explain"
	"attribution/internal/store"
	"attribution/internal/timewin"
)

// ExplainOptions parameterizes one ordered explanation run.
type ExplainOptions struct {
	WindowID       string
	Metric         string
	Phase          string
	TriggerBatchID string
	At             time.Time
}

// ExplainWindow picks the newest snapshot for the window, builds the ordered
// explanations, persists the run file and upserts the case timeline. A new
// case is created only when the run detects an anomaly.
func (s *Service) ExplainWindow(opts ExplainOptions) (*domain.Run, *domain.Case, error) {
	if opts.Metric == "" {
		opts.Metric = defaultMetric
	}
	if opts.Phase == "" {
		opts.Phase = domain.PhaseInitial
	}
	snap := store.LatestSnapshotForWindow(s.Store, opts.WindowID, opts.Metric)
	if snap == nil {
		return nil, nil, fmt.Errorf("no snapshot for window %s/%s; ingest a batch first", opts.WindowID, opts.Metric)
	}
	baseline, hasBaseline := s.Store.Baselines[opts.WindowID]
	if !hasBaseline {
		baseline = snap.Agg.Value
	}

	var priorRun *domain.Run
	for i := range s.Store.Runs {
		r := &s.Store.Runs[i]
		if r.WindowID == opts.WindowID && r.Metric == opts.Metric {
			priorRun = r
		}
	}

	deviation := explain.Deviation(snap.Agg.Value, baseline)
	anomaly := explain.IsAnomaly(deviation)
	exps := explain.Build(explain.Input{
		WindowID: opts.WindowID, Metric: opts.Metric, Baseline: baseline,
		Snapshot: *snap, PriorRun: priorRun, Records: s.Store.Records,
		Calibers: s.Store.Calibers, Evidence: s.Store.Evidence, Phase: opts.Phase,
	})

	runID, seq := store.NextRunID(s.Store)
	run := domain.Run{
		RunID:          runID,
		Seq:            seq,
		CreatedAt:      opts.At,
		WindowID:       opts.WindowID,
		Metric:         opts.Metric,
		TriggerBatchID: opts.TriggerBatchID,
		Phase:          opts.Phase,
		CaliberID:      snap.CaliberID,
		SnapshotID:     snap.SnapshotID,
		Baseline:       baseline,
		Observed:       snap.Agg.Value,
		Deviation:      deviation,
		Anomaly:        anomaly,
		PrimaryCause:   explain.PrimaryCause(exps),
		Explanations:   exps,
	}
	if prev, ok := aggregate.PreviousCaliber(s.Store.Calibers, snap.CaliberID, opts.Metric); ok {
		run.PreviousCaliberID = prev.ID
	}

	s.Store.Runs = append(s.Store.Runs, run)
	if err := s.Writer.WriteRun(run); err != nil {
		return nil, nil, err
	}

	caseID := domain.CaseID(opts.WindowID, opts.Metric)
	c := store.FindCase(s.Store, caseID)
	if c == nil {
		if !anomaly {
			if err := s.persist(); err != nil {
				return &run, nil, err
			}
			return &run, nil, nil
		}
		store.NextCaseSeq(s.Store)
		c = &domain.Case{
			CaseID:          caseID,
			Metric:          opts.Metric,
			WindowID:        opts.WindowID,
			Status:          domain.CasePending,
			DetectedAt:      opts.At,
			UpdatedAt:       opts.At,
			Baseline:        baseline,
			FirstRunID:      run.RunID,
			BeforeRunID:     run.RunID,
			AfterRunID:      run.RunID,
			CurrentRunID:    run.RunID,
			ConfirmationIDs: []string{},
			Gaps:            []domain.Gap{},
			History: []domain.HistoryEvent{{
				At:    opts.At,
				Kind:  domain.HistoryDetected,
				RunID: run.RunID,
				Note: fmt.Sprintf("检测到异常：观测 %s vs 基线 %s（%s%%），生成首次有序解释",
					formatAmount(run.Observed), formatAmount(baseline), timewin.FormatPercent(deviation)),
			}},
		}
		s.Store.Cases = append(s.Store.Cases, *c)
	} else {
		c.CurrentRunID = run.RunID
		c.UpdatedAt = opts.At
		if opts.Phase == domain.PhaseBackfill {
			c.AfterRunID = run.RunID
			c.History = append(c.History, domain.HistoryEvent{
				At:    opts.At,
				Kind:  domain.HistoryExplained,
				RunID: run.RunID,
				Note: fmt.Sprintf("批次 %s（%s）后重新解释：异常=%t，主因候选=%s",
					opts.TriggerBatchID, opts.Phase, anomaly, run.PrimaryCause),
			})
		} else {
			c.BeforeRunID = run.RunID
			c.AfterRunID = run.RunID
		}
	}

	if err := s.persist(); err != nil {
		return &run, c, err
	}
	return &run, c, nil
}

func formatAmount(v float64) string {
	return fmt.Sprintf("%g", v)
}

func explanationByCause(run *domain.Run, cause string) domain.Explanation {
	if run == nil {
		return domain.Explanation{Cause: cause, RequiredWindow: ""}
	}
	for _, ex := range run.Explanations {
		if ex.Cause == cause {
			return ex
		}
	}
	return domain.Explanation{Cause: cause}
}

// BuildComparison assembles the side-by-side before/after bundle for a case.
func (s *Service) BuildComparison(c *domain.Case) domain.ComparisonBundle {
	beforeRun := store.FindRun(s.Store, c.BeforeRunID)
	if beforeRun == nil {
		beforeRun = store.LatestRunForCase(s.Store, c)
	}
	afterRun := store.FindRun(s.Store, c.AfterRunID)
	if afterRun == nil {
		afterRun = store.LatestRunForCase(s.Store, c)
	}
	var beforeSnap, afterSnap *domain.Snapshot
	if beforeRun != nil {
		beforeSnap = store.FindSnapshot(s.Store, beforeRun.SnapshotID)
	}
	if afterRun != nil {
		afterSnap = store.FindSnapshot(s.Store, afterRun.SnapshotID)
	}

	pairs := make([]domain.ExplanationPair, 0, len(domain.CauseOrder))
	for _, cause := range domain.CauseOrder {
		pairs = append(pairs, domain.ExplanationPair{
			Cause:  cause,
			Before: explanationByCause(beforeRun, cause),
			After:  explanationByCause(afterRun, cause),
		})
	}

	caseCopy := *c
	return domain.ComparisonBundle{
		Case:             &caseCopy,
		BeforeRun:        beforeRun,
		AfterRun:         afterRun,
		BeforeSnapshot:   beforeSnap,
		AfterSnapshot:    afterSnap,
		ExplanationPairs: pairs,
	}
}

// WriteComparisons writes one before/after JSON file per case.
func (s *Service) WriteComparisons() ([]domain.ComparisonBundle, error) {
	bundles := make([]domain.ComparisonBundle, 0, len(s.Store.Cases))
	for i := range s.Store.Cases {
		b := s.BuildComparison(&s.Store.Cases[i])
		bundles = append(bundles, b)
		if err := s.Writer.WriteComparison(b); err != nil {
			return nil, err
		}
	}
	return bundles, nil
}

// BuildReport aggregates counts, deliveries and all comparison bundles.
func (s *Service) BuildReport(dataDirLabel string, at time.Time) domain.Report {
	counts := domain.ReportCounts{
		Batches:       len(s.Store.Batches),
		Deliveries:    len(s.Store.Deliveries),
		Records:       len(s.Store.Records),
		Snapshots:     len(s.Store.Snapshots),
		Runs:          len(s.Store.Runs),
		Confirmations: len(s.Store.Confirmations),
		Cases:         len(s.Store.Cases),
	}
	bundles := make([]domain.ComparisonBundle, 0, len(s.Store.Cases))
	for i := range s.Store.Cases {
		c := &s.Store.Cases[i]
		if c.Status == domain.CaseConfirmed {
			counts.ConfirmedCases++
		} else {
			counts.PendingReviewCases++
		}
		bundles = append(bundles, s.BuildComparison(c))
	}
	return domain.Report{
		GeneratedAt: at,
		DataDir:     dataDirLabel,
		Counts:      counts,
		Deliveries:  s.Store.Deliveries,
		Cases:       bundles,
	}
}

// WriteReport builds and writes the aggregated report JSON.
func (s *Service) WriteReport(reportPath, dataDirLabel string, at time.Time) error {
	return artifacts.WriteReport(reportPath, s.BuildReport(dataDirLabel, at))
}
