package demo

import (
	"errors"
	"fmt"
	"time"

	"fieldmap/internal/fieldmap"
	"fieldmap/internal/mockdata"
)

// Options controls deterministic demo output locations and clock.
type Options struct {
	LedgerPath string
	ReportPath string
	Now        time.Time
}

// Result contains the final in-memory ledger and report.
type Result struct {
	Ledger *fieldmap.Ledger
	Report *Report
}

// Run executes the default local mock lifecycle with the current clock.
func Run() (*Result, error) {
	return RunWithOptions(Options{
		LedgerPath: DefaultLedgerPath,
		ReportPath: DefaultReportPath,
		Now:        time.Now(),
	})
}

// RunWithOptions executes scan, blocked query, failed/successful human
// confirmations, cross-table separation, final gated query, and JSON output.
func RunWithOptions(options Options) (*Result, error) {
	if options.LedgerPath == "" {
		options.LedgerPath = DefaultLedgerPath
	}
	if options.ReportPath == "" {
		options.ReportPath = DefaultReportPath
	}
	if options.Now.IsZero() {
		options.Now = time.Now()
	}
	current := options.Now
	tick := func() time.Time {
		current = current.Add(time.Second)
		return current
	}
	saveLedger := func(ledger *fieldmap.Ledger) error {
		return fieldmap.SaveLedger(ledger, options.LedgerPath)
	}

	ledger := fieldmap.NewLedger(mockdata.UID, mockdata.FullCatalog(), mockdata.Lexicon(), current)
	ledger.Routes = mockdata.MetricRoutes()
	ledger.SyncCandidates(tick())
	if err := saveLedger(ledger); err != nil {
		return nil, fmt.Errorf("persist initial scan: %w", err)
	}

	records := mockdata.Records()
	stalePairs := fieldmap.BuildStalePairs(ledger, records)

	blockedAt := tick()
	blockedQuery, blockedErr := fieldmap.RunQuery(ledger, records, "avg_order_gmv", blockedAt)
	if !errors.Is(blockedErr, fieldmap.ErrQueryDisabled) {
		return nil, fmt.Errorf("expected query before confirmation to be blocked, got err=%v", blockedErr)
	}
	if err := saveLedger(ledger); err != nil {
		return nil, fmt.Errorf("persist blocked query audit: %w", err)
	}

	badGMVAt := tick()
	badGMVReview := mockdata.WrongUnitGMVReview(badGMVAt.Format(time.RFC3339))
	if _, err := ledger.ConfirmCandidate(mockdata.GMVCandidateID(), badGMVReview, badGMVAt); !errors.Is(err, fieldmap.ErrConfirmationGate) {
		return nil, fmt.Errorf("expected wrong-unit GMV confirmation to fail gate, got %v", err)
	}
	if err := saveLedger(ledger); err != nil {
		return nil, fmt.Errorf("persist failed GMV confirmation: %w", err)
	}

	goodGMVAt := tick()
	goodGMVReview := mockdata.GoodGMVReview(goodGMVAt.Format(time.RFC3339))
	if _, err := ledger.ConfirmCandidate(mockdata.GMVCandidateID(), goodGMVReview, goodGMVAt); err != nil {
		return nil, fmt.Errorf("confirm GMV mapping: %w", err)
	}
	if err := saveLedger(ledger); err != nil {
		return nil, fmt.Errorf("persist confirmed GMV mapping: %w", err)
	}

	orderAt := tick()
	orderReview := mockdata.GoodOrderIDReview(orderAt.Format(time.RFC3339))
	if _, err := ledger.ConfirmCandidate(mockdata.OrderIDCandidateID(), orderReview, orderAt); err != nil {
		return nil, fmt.Errorf("confirm denominator mapping: %w", err)
	}
	if err := saveLedger(ledger); err != nil {
		return nil, fmt.Errorf("persist confirmed denominator mapping: %w", err)
	}

	collisionAt := tick()
	collisionReview := mockdata.CollisionReview(collisionAt.Format(time.RFC3339))
	if _, err := ledger.ConfirmCandidate(mockdata.AmountCollisionCandidateID(), collisionReview, collisionAt); !errors.Is(err, fieldmap.ErrConfirmationGate) {
		return nil, fmt.Errorf("expected cross-table amount collision to fail gate, got %v", err)
	}
	if err := saveLedger(ledger); err != nil {
		return nil, fmt.Errorf("persist failed collision confirmation: %w", err)
	}

	separateAmountAt := tick()
	if _, err := ledger.DecideSeparate(
		mockdata.AmountCollisionCandidateID(),
		mockdata.Reviewer,
		"keep_separate",
		"order_items.amount 与 payments.amount 的含义、粒度均不同；同名跨表字段保持分开。",
		fieldmap.MappingSeparated,
		separateAmountAt,
	); err != nil {
		return nil, fmt.Errorf("separate amount collision: %w", err)
	}

	separateOrderIDsAt := tick()
	for _, candidate := range ledger.Candidates {
		if candidate.Kind != fieldmap.CandidateNameCollision || candidate.Source.Name != "order_id" {
			continue
		}
		if _, err := ledger.DecideSeparate(
			candidate.ID,
			mockdata.Reviewer,
			"keep_separate",
			"不同表中的 order_id 是各自表的限定字段；同名不合并为同一字段身份。",
			fieldmap.MappingSeparated,
			separateOrderIDsAt,
		); err != nil {
			return nil, fmt.Errorf("separate cross-table order_id collision %s: %w", candidate.ID, err)
		}
	}
	if err := saveLedger(ledger); err != nil {
		return nil, fmt.Errorf("persist separation decisions: %w", err)
	}

	ledger.RefreshRoutes()
	finalAt := tick()
	finalQuery, err := fieldmap.RunQuery(ledger, records, "avg_order_gmv", finalAt)
	if err != nil {
		return nil, fmt.Errorf("final gated query should be enabled: %w", err)
	}
	if err := saveLedger(ledger); err != nil {
		return nil, fmt.Errorf("persist final query audit: %w", err)
	}

	report := &Report{
		Format:                         fieldmap.ReportFormat,
		UID:                            mockdata.UID,
		GeneratedAt:                    tick().Format(time.RFC3339),
		LedgerPath:                     options.LedgerPath,
		ReportPath:                     options.ReportPath,
		Summary:                        buildSummary(ledger, finalQuery),
		StaleSplitBeforeConfirmation:   stalePairs,
		BlockedQueryBeforeConfirmation: blockedQuery,
		FinalQuery:                     finalQuery,
		Candidates:                     ledger.Candidates,
		Mappings:                       ledger.SortedMappings(),
		QueryAudit:                     append([]fieldmap.QueryAudit(nil), ledger.QueryAudit...),
	}
	if err := fieldmap.WriteReport(options.ReportPath, report); err != nil {
		return nil, fmt.Errorf("write report: %w", err)
	}
	if _, err := fieldmap.LoadLedger(options.LedgerPath); err != nil {
		return nil, fmt.Errorf("verify persisted ledger reload: %w", err)
	}
	return &Result{Ledger: ledger, Report: report}, nil
}
