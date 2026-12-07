package fieldmap_test

import (
	"testing"

	"fieldmap/internal/fieldmap"
	"fieldmap/internal/mockdata"
)

func TestCandidateMatcherCoversAbbreviationAndCrossTableHomonyms(t *testing.T) {
	matcher := fieldmap.NewMatcher(mockdata.FullCatalog(), mockdata.Lexicon())
	candidates := matcher.Candidates()
	byID := make(map[string]fieldmap.Candidate, len(candidates))
	for _, candidate := range candidates {
		byID[candidate.ID] = candidate
	}

	gmv, ok := byID[mockdata.GMVCandidateID()]
	if !ok {
		t.Fatalf("GMV abbreviation candidate %q not found", mockdata.GMVCandidateID())
	}
	if gmv.Kind != fieldmap.CandidateSemanticAlias {
		t.Fatalf("GMV candidate kind = %q, want %q", gmv.Kind, fieldmap.CandidateSemanticAlias)
	}
	if !gmv.DimensionMatch || !gmv.Recommended {
		t.Fatalf("GMV rename should match all dimensions and be recommended: %+v", gmv)
	}
	if !containsSignal(gmv.Signals, "abbreviation_expansion:gmv=>gross merchandise value") {
		t.Fatalf("GMV signals missing abbreviation expansion: %v", gmv.Signals)
	}
	assertUniqueSignals(t, gmv.Signals)

	orderRename, ok := byID[mockdata.OrderIDCandidateID()]
	if !ok || !orderRename.DimensionMatch || !orderRename.Recommended {
		t.Fatalf("denominator rename candidate invalid: ok=%v candidate=%+v", ok, orderRename)
	}

	collision, ok := byID[mockdata.AmountCollisionCandidateID()]
	if !ok {
		t.Fatalf("amount collision candidate %q not found", mockdata.AmountCollisionCandidateID())
	}
	if !collision.CrossTable || !collision.SamePhysicalName {
		t.Fatalf("amount candidate must be cross-table same name: %+v", collision)
	}
	if collision.DimensionMatch || collision.Recommended {
		t.Fatalf("cross-table amount collision must not auto-recommend: %+v", collision)
	}
	if len(collision.DimensionDifferences) == 0 {
		t.Fatal("amount collision should record meaning/grain differences")
	}

	itemRef := mockdata.AmountItem()
	paymentRef := mockdata.AmountPayment()
	if itemRef.Key() == paymentRef.Key() {
		t.Fatal("cross-table same-name fields must have distinct qualified keys")
	}
	itemField, itemOK := matcher.Field(itemRef)
	paymentField, paymentOK := matcher.Field(paymentRef)
	if !itemOK || !paymentOK {
		t.Fatalf("catalog fields missing: item=%v payment=%v", itemOK, paymentOK)
	}
	if itemField.Dimensions.Equal(paymentField.Dimensions) {
		t.Fatal("item amount and payment amount must remain dimensionally distinct")
	}
}

func TestCandidateIDsAreDeterministic(t *testing.T) {
	first := fieldmap.NewMatcher(mockdata.FullCatalog(), mockdata.Lexicon()).Candidates()
	second := fieldmap.NewMatcher(mockdata.FullCatalog(), mockdata.Lexicon()).Candidates()
	if len(first) != len(second) {
		t.Fatalf("candidate count changed: %d vs %d", len(first), len(second))
	}
	for i := range first {
		if first[i].ID != second[i].ID || first[i].Source.Key() != second[i].Source.Key() || first[i].Target.Key() != second[i].Target.Key() {
			t.Fatalf("candidate %d is not deterministic: %+v vs %+v", i, first[i], second[i])
		}
	}
}

func containsSignal(signals []string, wanted string) bool {
	for _, signal := range signals {
		if signal == wanted {
			return true
		}
	}
	return false
}

func assertUniqueSignals(t *testing.T, signals []string) {
	t.Helper()
	seen := make(map[string]struct{}, len(signals))
	for _, signal := range signals {
		if _, exists := seen[signal]; exists {
			t.Fatalf("duplicate signal %q in %v", signal, signals)
		}
		seen[signal] = struct{}{}
	}
}
