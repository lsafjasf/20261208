package detect

import (
	"testing"

	"outlierreview/internal/domain"
)

func baseRecords() []domain.Record {
	raw := []string{"100", "102", "98", "101", "99", "103", "97", "100", "100"}
	recs := make([]domain.Record, 0, len(raw))
	for i, v := range raw {
		recs = append(recs, domain.Record{
			ID:       "b" + string(rune('0'+i)),
			Field:    "amount",
			Original: domain.ParseNumber(v),
			Evidence: domain.Evidence{Source: "ledger", Min: 0, Max: 100000},
		})
	}
	return recs
}

func TestDetectsRealExtremeAndEntryError(t *testing.T) {
	recs := baseRecords()
	recs = append(recs,
		domain.Record{ID: "real", Field: "amount", Original: domain.ParseNumber("950"),
			Evidence: domain.Evidence{Source: "ledger", Min: 0, Max: 100000}},
		domain.Record{ID: "fatfinger", Field: "amount", Original: domain.ParseNumber("999999"),
			Evidence: domain.Evidence{Source: "ledger", Min: 0, Max: 100000}},
	)
	snap := Snapshot("amount", recs)

	for _, id := range []string{"real", "fatfinger"} {
		var rec domain.Record
		for _, r := range recs {
			if r.ID == id {
				rec = r
			}
		}
		result := Evaluate(rec, snap)
		if len(result.Reasons) == 0 {
			t.Fatalf("%s expected to be a candidate", id)
		}
		if result.Suggested == nil {
			t.Fatalf("%s expected a suggested fix", id)
		}
	}
}

func TestNonFiniteAndMissingAreCandidates(t *testing.T) {
	recs := baseRecords()
	snap := Snapshot("amount", recs)

	nan := domain.Record{ID: "nan", Field: "amount", Original: domain.ParseNumber("NaN"),
		Evidence: domain.Evidence{Min: 0, Max: 100}}
	missing := domain.Record{ID: "missing", Field: "amount", Original: domain.ParseNumber(""),
		Evidence: domain.Evidence{Min: 0, Max: 100}}

	if got := Evaluate(nan, snap); !containsReason(got.Reasons, domain.ReasonNonFinite) {
		t.Fatalf("NaN reasons = %v", got.Reasons)
	}
	if got := Evaluate(missing, snap); !containsReason(got.Reasons, domain.ReasonMissing) {
		t.Fatalf("missing reasons = %v", got.Reasons)
	}
}

func TestEvidenceRangeViolation(t *testing.T) {
	recs := baseRecords()
	snap := Snapshot("amount", recs)
	rec := domain.Record{ID: "neg", Field: "amount", Original: domain.ParseNumber("-50"),
		Evidence: domain.Evidence{Source: "ledger", Min: 0, Max: 100000}}

	got := Evaluate(rec, snap)
	if !containsReason(got.Reasons, domain.ReasonEvidenceRange) {
		t.Fatalf("reasons = %v, want evidence range", got.Reasons)
	}
	if got.Suggested == nil || got.Suggested.Value != 0 {
		t.Fatalf("suggestion should clamp to evidence min 0, got %+v", got.Suggested)
	}
}

func TestNormalValueNotCandidate(t *testing.T) {
	recs := baseRecords()
	snap := Snapshot("amount", recs)
	rec := recs[0]
	if got := Evaluate(rec, snap); len(got.Reasons) != 0 {
		t.Fatalf("normal value flagged: %v", got.Reasons)
	}
}

func containsReason(reasons []string, want string) bool {
	for _, r := range reasons {
		if r == want {
			return true
		}
	}
	return false
}
