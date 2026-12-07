package fieldmap_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"fieldmap/internal/fieldmap"
	"fieldmap/internal/mockdata"
)

var testClock = time.Date(2026, 12, 8, 1, 2, 3, 0, time.UTC)

func newTestLedger(t *testing.T) *fieldmap.Ledger {
	t.Helper()
	ledger := fieldmap.NewLedger(mockdata.UID, mockdata.FullCatalog(), mockdata.Lexicon(), testClock)
	ledger.Routes = mockdata.MetricRoutes()
	ledger.SyncCandidates(testClock)
	return ledger
}

func TestQueryBlockedUntilAllDimensionsConfirmed(t *testing.T) {
	ledger := newTestLedger(t)
	records := mockdata.Records()

	blocked, err := fieldmap.RunQuery(ledger, records, "avg_order_gmv", testClock)
	if !errors.Is(err, fieldmap.ErrQueryDisabled) {
		t.Fatalf("initial query error = %v, want ErrQueryDisabled", err)
	}
	if blocked.Allowed || blocked.Value != nil {
		t.Fatalf("initial query must be blocked without a value: %+v", blocked)
	}
	if len(blocked.MissingMappingIDs) != 2 {
		t.Fatalf("missing mappings = %v, want numerator and denominator", blocked.MissingMappingIDs)
	}

	badReview := mockdata.WrongUnitGMVReview(testClock.Format(time.RFC3339))
	if _, err := ledger.ConfirmCandidate(mockdata.GMVCandidateID(), badReview, testClock); !errors.Is(err, fieldmap.ErrConfirmationGate) {
		t.Fatalf("wrong-unit confirmation error = %v, want ErrConfirmationGate", err)
	}
	gmvMapping, ok := ledger.MappingByID(mockdata.GMVMappingID())
	if !ok {
		t.Fatal("GMV mapping was not created for failed attempt")
	}
	if gmvMapping.Status != fieldmap.MappingPending || len(gmvMapping.Attempts) != 1 || gmvMapping.Attempts[0].Success {
		t.Fatalf("failed attempt not retained correctly: %+v", gmvMapping)
	}

	if _, err := ledger.ConfirmCandidate(
		mockdata.GMVCandidateID(),
		mockdata.GoodGMVReview(testClock.Format(time.RFC3339)),
		testClock,
	); err != nil {
		t.Fatalf("valid GMV confirmation failed: %v", err)
	}
	afterNumerator, err := fieldmap.RunQuery(ledger, records, "avg_order_gmv", testClock.Add(time.Second))
	if !errors.Is(err, fieldmap.ErrQueryDisabled) {
		t.Fatalf("query after only numerator confirmation should remain blocked: %v", err)
	}
	if len(afterNumerator.MissingMappingIDs) != 1 || afterNumerator.MissingMappingIDs[0] != mockdata.OrderIDMappingID() {
		t.Fatalf("denominator mapping should still be missing: %+v", afterNumerator.MissingMappingIDs)
	}

	if _, err := ledger.ConfirmCandidate(
		mockdata.OrderIDCandidateID(),
		mockdata.GoodOrderIDReview(testClock.Format(time.RFC3339)),
		testClock.Add(2*time.Second),
	); err != nil {
		t.Fatalf("valid denominator confirmation failed: %v", err)
	}
	result, err := fieldmap.RunQuery(ledger, records, "avg_order_gmv", testClock.Add(3*time.Second))
	if err != nil {
		t.Fatalf("final query failed: %v", err)
	}
	if !result.Allowed || result.Value == nil || *result.Value != 320 {
		t.Fatalf("final result = %+v, want value 320", result)
	}
	if result.Unit != "CNY_yuan" || result.Grain != "order" {
		t.Fatalf("result dimensions = unit %q grain %q, want CNY_yuan/order", result.Unit, result.Grain)
	}
	if result.NumeratorTotal != 1600 || result.DenominatorTotal != 5 {
		t.Fatalf("totals = numerator %.2f denominator %d, want 1600/5", result.NumeratorTotal, result.DenominatorTotal)
	}
	if len(result.NumeratorContributions) != 2 || len(result.DenominatorContributions) != 2 {
		t.Fatalf("route contributions = %d numerator / %d denominator", len(result.NumeratorContributions), len(result.DenominatorContributions))
	}
	if !ledger.Routes[0].Enabled {
		t.Fatal("metric route should be enabled after all mappings confirm")
	}
	if len(ledger.QueryAudit) < 3 {
		t.Fatalf("query audit entries = %d, want blocked and allowed decisions", len(ledger.QueryAudit))
	}
}

func TestCrossTableSameNameCollisionStaysSeparateAndPersists(t *testing.T) {
	ledger := newTestLedger(t)
	collisionMappingID := fieldmap.StableID("map", mockdata.AmountItem().Key(), mockdata.AmountPayment().Key())

	if _, err := ledger.ConfirmCandidate(
		mockdata.AmountCollisionCandidateID(),
		mockdata.CollisionReview(testClock.Format(time.RFC3339)),
		testClock,
	); !errors.Is(err, fieldmap.ErrConfirmationGate) {
		t.Fatalf("collision confirmation error = %v, want gate failure", err)
	}
	if _, err := ledger.DecideSeparate(
		mockdata.AmountCollisionCandidateID(), mockdata.Reviewer, "keep_separate", "dimensions differ",
		fieldmap.MappingSeparated, testClock,
	); err != nil {
		t.Fatalf("separate decision failed: %v", err)
	}
	mapping, ok := ledger.MappingByID(collisionMappingID)
	if !ok || mapping.Status != fieldmap.MappingSeparated {
		t.Fatalf("collision mapping not separated: ok=%v mapping=%+v", ok, mapping)
	}

	path := filepath.Join(t.TempDir(), "ledger.json")
	if err := fieldmap.SaveLedger(ledger, path); err != nil {
		t.Fatalf("save ledger: %v", err)
	}
	loaded, err := fieldmap.LoadLedger(path)
	if err != nil {
		t.Fatalf("reload ledger: %v", err)
	}
	reloaded, ok := loaded.MappingByID(collisionMappingID)
	if !ok || reloaded.Status != fieldmap.MappingSeparated || len(reloaded.Attempts) != 2 {
		t.Fatalf("separation history was not persisted: %+v ok=%v", reloaded, ok)
	}
}

func TestStaleViewSplitsRenamedMetricByPhysicalID(t *testing.T) {
	ledger := newTestLedger(t)
	pairs := fieldmap.BuildStalePairs(ledger, mockdata.Records())
	var gmvPair *fieldmap.StalePair
	for i := range pairs {
		if pairs[i].CanonicalMeaning == "gross_merchandise_value" {
			gmvPair = &pairs[i]
		}
	}
	if gmvPair == nil {
		t.Fatalf("GMV stale pair not found in %+v", pairs)
	}
	if gmvPair.Source.Ref.Name != "gmv" || gmvPair.Source.NumericSum != 600 {
		t.Fatalf("legacy GMV summary wrong: %+v", gmvPair.Source)
	}
	if gmvPair.Target.Ref.Name != "gross_merchandise_value" || gmvPair.Target.NumericSum != 1000 {
		t.Fatalf("renamed GMV summary wrong: %+v", gmvPair.Target)
	}
	if gmvPair.Warning == "" {
		t.Fatal("stale pair should explain the duplicate-metric risk")
	}

	raw := fieldmap.SummarizeRawFields(mockdata.Records())
	byRef := make(map[string]fieldmap.RawFieldSummary, len(raw))
	for _, summary := range raw {
		byRef[summary.Ref.Key()] = summary
	}
	oldDenominator := byRef[mockdata.OrderIDSource().Key()]
	newDenominator := byRef[mockdata.OrderIDTarget().Key()]
	if oldDenominator.DistinctValues != 3 || newDenominator.DistinctValues != 2 {
		t.Fatalf("raw denominator split = old %d new %d, want 3/2", oldDenominator.DistinctValues, newDenominator.DistinctValues)
	}
}
