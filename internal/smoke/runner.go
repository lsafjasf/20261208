package smoke

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type RunOptions struct {
	OutDir       string
	BaselinePath string
	RunID        string
	Seed         bool
	Now          func() time.Time
	Prober       *Prober
}

func RunCheck(ctx context.Context, cfg Config, options RunOptions) (Result, error) {
	if options.OutDir == "" {
		return Result{}, fmt.Errorf("out dir is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := cfg.Validate(); err != nil {
		return Result{}, fmt.Errorf("validate config: %w", err)
	}
	if err := os.MkdirAll(options.OutDir, 0o755); err != nil {
		return Result{}, err
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	started := now().UTC()
	runID := options.RunID
	if runID == "" {
		runID = fmt.Sprintf("run-%d", started.UnixNano())
	}
	if options.BaselinePath == "" {
		options.BaselinePath = filepath.Join(options.OutDir, FileBaselines)
	}
	prober := options.Prober
	if prober == nil {
		prober = NewProber()
	}

	history, err := LoadBaselineHistory(options.BaselinePath)
	if err != nil {
		return Result{}, fmt.Errorf("load baselines: %w", err)
	}

	steps := make([]StepResult, 0, len(cfg.Probes))
	for _, spec := range cfg.Probes {
		steps = append(steps, prober.Probe(ctx, spec))
	}
	summary := Summarize(steps)
	comparison := BuildComparison(cfg.Service, cfg.Version, runID, steps, history)
	comparison.Seed = options.Seed
	if options.Seed {
		comparison.GateFailures = filterProbeFailures(comparison.GateFailures)
		comparison.BaselineUsedForGate = false
		comparison.Passed = len(comparison.GateFailures) == 0
	}

	completed := now().UTC()
	passed := comparison.Passed
	reasons := GateReasons(comparison.GateFailures)
	receiptReasons := reasons
	if options.Seed && passed {
		receiptReasons = []string{"seed run establishes a baseline and does not issue a release receipt"}
	}
	receipt := BuildReceipt(cfg, runID, summary, comparison, completed, receiptReasons)

	attempt := AttemptRecord{
		Service:     cfg.Service,
		Version:     cfg.Version,
		RunID:       runID,
		CompletedAt: completed,
		Healthy:     passed,
		Seed:        options.Seed,
		Summary:     summary,
		Probes:      BaselineProbes(steps),
	}
	history.Append(attempt)

	runReport := RunReport{
		Schema:      SchemaVersion,
		RunID:       runID,
		Service:     cfg.Service,
		Version:     cfg.Version,
		ReleaseID:   cfg.ReleaseID,
		Seed:        options.Seed,
		StartedAt:   started,
		CompletedAt: completed,
		Probes:      steps,
		Summary:     summary,
		Passed:      passed,
		Reasons:     reasons,
	}
	failures := buildFailuresReport(cfg, runID, steps, comparison.GateFailures)
	rollback := buildRollbackReport(cfg, runID, steps, comparison, passed, options.Seed)

	result := Result{
		Report:     runReport,
		Comparison: comparison,
		Failures:   failures,
		Rollback:   rollback,
		Receipt:    receipt,
		Baselines:  history,
		Files:      make(map[string]string),
	}
	if err := persistResult(options, &result); err != nil {
		return Result{}, err
	}
	return result, nil
}

func filterProbeFailures(failures []GateFailure) []GateFailure {
	filtered := make([]GateFailure, 0, len(failures))
	for _, failure := range failures {
		if IsProbeOutcome(failure.Code) {
			filtered = append(filtered, failure)
		}
	}
	return filtered
}

func IsProbeOutcome(code string) bool {
	switch code {
	case OutcomeTimeout, OutcomeBusinessFailure, OutcomeTransportError, OutcomeLatencyBudgetExceeded:
		return true
	default:
		return false
	}
}
