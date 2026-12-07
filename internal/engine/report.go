package engine

import "snapstudy/internal/domain"

// ConflictEvent describes a trend that contradicts the prior active
// claim for the same metric + method + time window.
type ConflictEvent struct {
	Metric     string            `json:"metric"`
	Window     domain.TimeWindow `json:"window"`
	OldClaimID string            `json:"oldClaimId"`
	NewClaimID string            `json:"newClaimId"`
	OldTrend   domain.Trend      `json:"oldTrend"`
	NewTrend   domain.Trend      `json:"newTrend"`
}

// BuildReport creates a new report version from a snapshot. Only claims
// affected by new/changed/withdrawn slices are re-evaluated; unaffected
// claims carry forward unchanged. Old report files are never modified.
func (e *Engine) BuildReport(snapshotID, note string) (*domain.Report, []ConflictEvent, error) {
	snap, err := e.st.LoadSnapshot(snapshotID)
	if err != nil {
		return nil, nil, err
	}
	var conflicts []ConflictEvent
	claimIDs := []string{}

	if _, err := e.InvalidateWithdrawnClaims(snap); err != nil {
		return nil, nil, err
	}

	alreadyReferenced := map[string]bool{}
	// Carry forward every claim from the newest prior report first.
	// Affected metrics then get an additional, freshly evaluated claim;
	// unaffected claims are reused byte-for-byte.
	if history := e.st.ReportHistory(); len(history) > 0 {
		prevReport, err := e.st.LoadReport(history[len(history)-1])
		if err != nil {
			return nil, nil, err
		}
		claimIDs = append(claimIDs, prevReport.ClaimIDs...)
		for _, cid := range prevReport.ClaimIDs {
			prevClaim, err := e.st.LoadClaim(cid)
			if err != nil {
				return nil, nil, err
			}
			alreadyReferenced[prevClaim.SliceID] = true
		}
	}

	for _, sliceID := range snap.SliceOrder {
		if alreadyReferenced[sliceID] {
			continue
		}
		sl, err := e.st.LoadFrozenSlice(snapshotID, sliceID)
		if err != nil {
			return nil, nil, err
		}
		claim, conflict, err := e.evaluateClaim(snap, sl)
		if err != nil {
			return nil, nil, err
		}
		if conflict != nil {
			conflicts = append(conflicts, *conflict)
		}
		if err := e.st.SaveClaim(claim); err != nil {
			return nil, nil, err
		}
		claimIDs = append(claimIDs, claim.ID)
	}

	rid, err := e.st.NextID("report")
	if err != nil {
		return nil, nil, err
	}
	version := len(e.st.ReportHistory()) + 1
	report := &domain.Report{
		ID: rid, Version: version, SnapshotID: snapshotID,
		Window: unionWindow(snap, e.st), ClaimIDs: claimIDs,
		CreatedAt: e.now().UTC(), Note: note,
	}
	if err := e.st.SaveReport(report); err != nil {
		return nil, nil, err
	}
	return report, conflicts, nil
}

func (e *Engine) evaluateClaim(snap *domain.Snapshot, sl *domain.Slice) (*domain.Claim, *ConflictEvent, error) {
	tr := Trend(sl, sl.Window)
	id, err := e.st.NextID("claim")
	if err != nil {
		return nil, nil, err
	}
	claim := &domain.Claim{
		ID: id, Metric: sl.Metric, Method: MethodName, Window: sl.Window,
		Trend: tr, SnapshotID: snap.ID, SliceID: sl.ID,
		SliceVersion: sl.Version, CreatedAt: e.now().UTC(),
	}
	switch tr.Direction {
	case domain.Missing:
		claim.Status = domain.NoEvidence
	default:
		claim.Status = domain.Active
	}

	conflict := e.detectConflict(claim)
	if conflict != nil {
		claim.Status = domain.Conflicted
		claim.ConflictOf = conflict.OldClaimID
	}
	return claim, conflict, nil
}

func (e *Engine) detectConflict(claim *domain.Claim) *ConflictEvent {
	for _, cid := range e.st.ClaimsForMetric(claim.Metric) {
		old, err := e.st.LoadClaim(cid)
		if err != nil || old.Method != claim.Method {
			continue
		}
		if old.Status == domain.Invalidated || old.Status == domain.NoEvidence ||
			old.Trend.Direction == domain.Missing {
			continue
		}
		if !sameWindow(old.Window, claim.Window) {
			continue
		}
		if old.Trend.Direction == claim.Trend.Direction {
			continue
		}
		return &ConflictEvent{
			Metric: claim.Metric, Window: claim.Window,
			OldClaimID: old.ID, NewClaimID: claim.ID,
			OldTrend: old.Trend, NewTrend: claim.Trend,
		}
	}
	return nil
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func sameWindow(a, b domain.TimeWindow) bool {
	return a.Start.Equal(b.Start) && a.End.Equal(b.End)
}

func unionWindow(snap *domain.Snapshot, st interface {
	LoadFrozenSlice(string, string) (*domain.Slice, error)
}) domain.TimeWindow {
	var win domain.TimeWindow
	first := true
	for _, id := range snap.SliceOrder {
		sl, err := st.LoadFrozenSlice(snap.ID, id)
		if err != nil {
			continue
		}
		if first || sl.Window.Start.Before(win.Start) {
			win.Start = sl.Window.Start
		}
		if first || sl.Window.End.After(win.End) {
			win.End = sl.Window.End
		}
		first = false
	}
	return win
}
