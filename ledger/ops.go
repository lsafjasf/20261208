package ledger

import (
	"fmt"
	"path/filepath"
	"time"

	"blockimpute/impute"
	"blockimpute/series"
	"blockimpute/store"
)

// FilledPoints applies the active version's accepted estimates onto the
// provenance-tagged points. Observed slots are never touched; estimated slots
// keep their provenance and gain the filling estimate id.
func (l *Ledger) FilledPoints(points []series.Point) []series.Point {
	l.mu.Lock()
	defer l.mu.Unlock()

	out := append([]series.Point(nil), points...)
	if l.active == "" {
		return out
	}
	for _, e := range l.versions[l.active].Estimates {
		if e.Status != impute.StatusAccepted {
			continue
		}
		if e.Position < 0 || e.Position >= len(out) {
			continue
		}
		if out[e.Position].Provenance != series.ProvenanceEstimated {
			continue
		}
		out[e.Position].Value = e.Candidate
		out[e.Position].EstimateID = e.ID
	}
	return out
}

// Checkpoint is a rollback position: the ledger state captured before an
// upstream backfill or another potentially destructive operation.
type Checkpoint struct {
	ID            string            `json:"id"`
	Reason        string            `json:"reason"`
	CreatedAt     time.Time         `json:"created_at"`
	ActiveVersion string            `json:"active_version"`
	VersionStatus map[string]string `json:"version_status"`
	EstimateState map[string]string `json:"estimate_state"`
	Points        []series.Point    `json:"points"`
}

// SaveCheckpoint snapshots the current active version, every estimate status
// and the filled points, so Rollback can restore the exact pre-change state.
func (l *Ledger) SaveCheckpoint(id, reason string, points []series.Point, at time.Time) (Checkpoint, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	cp := Checkpoint{
		ID:            id,
		Reason:        reason,
		CreatedAt:     at.UTC(),
		ActiveVersion: l.active,
		VersionStatus: map[string]string{},
		EstimateState: map[string]string{},
		Points:        append([]series.Point(nil), points...),
	}
	for id, v := range l.versions {
		cp.VersionStatus[id] = v.Status
		for _, e := range v.Estimates {
			cp.EstimateState[e.ID] = e.Status
		}
	}
	path := filepath.Join(l.CheckpointsDir(), id+".json")
	if err := store.WriteJSON(path, cp); err != nil {
		return Checkpoint{}, err
	}
	return cp, nil
}

// LoadCheckpoint reads a previously saved rollback position.
func (l *Ledger) LoadCheckpoint(id string) (Checkpoint, error) {
	var cp Checkpoint
	err := store.ReadJSON(filepath.Join(l.CheckpointsDir(), id+".json"), &cp)
	return cp, err
}

// Rollback restores version and estimate statuses from a checkpoint and
// returns the point array captured at that moment. Newer tables are not
// deleted: they are marked rolled_back so history stays auditable.
func (l *Ledger) Rollback(cp Checkpoint, at time.Time) ([]series.Point, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	for id, v := range l.versions {
		status, known := cp.VersionStatus[id]
		if !known {
			status = StatusRolledBack
		}
		v.Status = status
		for i := range v.Estimates {
			if saved, ok := cp.EstimateState[v.Estimates[i].ID]; ok {
				v.Estimates[i].Status = saved
			}
		}
		if err := store.WriteJSON(l.versionPath(id), v); err != nil {
			return nil, err
		}
	}
	l.active = cp.ActiveVersion
	if err := l.saveIndex(); err != nil {
		return nil, err
	}
	return append([]series.Point(nil), cp.Points...), nil
}

// MarkSuperseded marks accepted estimates at the given positions as
// superseded by an upstream observation in every version, and returns the
// affected estimate ids. Version tables remain separate and unmerged.
func (l *Ledger) MarkSuperseded(positions []int, upstreamRef string, at time.Time) ([]string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	targets := map[int]bool{}
	for _, p := range positions {
		targets[p] = true
	}
	var affected []string
	for _, id := range l.order {
		v := l.versions[id]
		changed := false
		for i := range v.Estimates {
			e := &v.Estimates[i]
			if targets[e.Position] && e.Status == impute.StatusAccepted {
				e.Status = impute.StatusSuperseded
				e.SupersededBy = upstreamRef
				affected = append(affected, e.ID)
				changed = true
			}
		}
		if changed {
			if err := store.WriteJSON(l.versionPath(id), v); err != nil {
				return nil, err
			}
		}
	}
	if len(affected) == 0 {
		return nil, fmt.Errorf("ledger: no accepted estimates at positions %v", positions)
	}
	return affected, nil
}

// VersionOrder returns version ids from oldest to newest.
func (l *Ledger) VersionOrder() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.order...)
}
