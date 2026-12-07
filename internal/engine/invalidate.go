package engine

import "snapstudy/internal/domain"

// InvalidateWithdrawnClaims marks every claim bound to a slice that is
// now withdrawn. The original claim numbers stay on disk and inside old
// reports; the status change explains why they can no longer be cited.
// Re-estimating deleted numbers to keep the same conclusion is therefore
// structurally impossible: no new claim may reference a withdrawn slice.
func (e *Engine) InvalidateWithdrawnClaims(snap *domain.Snapshot) ([]string, error) {
	liveSlices := map[string]bool{}
	for _, sliceID := range snap.SliceOrder {
		liveSlices[sliceID] = true
	}
	allSlices, err := e.st.ListSlices()
	if err != nil {
		return nil, err
	}
	withdrawn := map[string]bool{}
	for _, sl := range allSlices {
		if sl.Withdrawn {
			withdrawn[sl.ID] = true
		}
	}
	var invalidated []string
	for _, reportID := range e.st.ReportHistory() {
		report, err := e.st.LoadReport(reportID)
		if err != nil {
			return nil, err
		}
		for _, cid := range report.ClaimIDs {
			claim, err := e.st.LoadClaim(cid)
			if err != nil {
				return nil, err
			}
			if claim.Status == domain.Invalidated ||
				liveSlices[claim.SliceID] ||
				!withdrawn[claim.SliceID] {
				continue
			}
			claim.Status = domain.Invalidated
			claim.InvalidReason = "bound slice " + claim.SliceID +
				" was withdrawn; conclusion is no longer reproducible and must not be re-estimated"
			if err := e.st.UpdateClaim(claim); err != nil {
				return nil, err
			}
			invalidated = append(invalidated, claim.ID)
		}
	}
	return invalidated, nil
}
