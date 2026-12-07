package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"outlierreview/internal/domain"
)

// Fingerprint derives a stable hash over every source-evidence field. Any
// change to the source, bounds, or note changes the fingerprint, which is the
// trigger for reopening a previously confirmed extreme value.
func Fingerprint(e domain.Evidence) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf(
		"%s\x1f%v\x1f%v\x1f%s",
		e.Source, e.Min, e.Max, e.Note,
	)))
	return hex.EncodeToString(sum[:])
}

// WithFingerprint fills the fingerprint field in place.
func WithFingerprint(e domain.Evidence) domain.Evidence {
	e.Fingerprint = Fingerprint(e)
	return e
}

// OutOfRange reports whether a finite value violates the source bounds.
// Non-finite values cannot be range-checked and are handled by detection.
func OutOfRange(n domain.Number, e domain.Evidence) bool {
	if !n.Finite {
		return false
	}
	return n.Value < e.Min || n.Value > e.Max
}

// Changed reports whether the current evidence differs from the fingerprint
// captured at confirmation time.
func Changed(e domain.Evidence, confirmedFP string) bool {
	if confirmedFP == "" {
		return true
	}
	return Fingerprint(e) != confirmedFP
}
