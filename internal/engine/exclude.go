package engine

import (
	"fmt"

	"faultrca/internal/domain"
	"faultrca/internal/store"
)

// Exclude records a manual "ruled out" rationale. Earlier exclusions are
// never deleted; a new exclusion can supersede them with a fresh reason.
func (e *Engine) Exclude(key domain.CandidateKey, reason, operator string) (*domain.Exclusion, error) {
	if reason == "" {
		return nil, fmt.Errorf("exclusion reason is required")
	}
	st, err := e.store.Load()
	if err != nil {
		return nil, err
	}
	now := e.now()
	for i := range st.Exclusions {
		if st.Exclusions[i].Key == key && st.Exclusions[i].Active {
			// Retain the prior rationale; close it before adding the new one.
			st.Exclusions[i].Active = false
			st.Exclusions[i].ReIncludedAt = now
			st.Exclusions[i].NewEvidence = "superseded by a fresh manual exclusion"
		}
	}
	exc := domain.Exclusion{
		ID:        fmt.Sprintf("exc-%d-%s-%s", len(st.Versions)+1, key.DeviceID, key.FaultCode),
		Key:       key,
		Reason:    reason,
		Operator:  operator,
		CreatedAt: now,
		Round:     len(st.Versions),
		Active:    true,
	}
	st.Exclusions = append(st.Exclusions, exc)
	if err := e.store.Save(st); err != nil {
		return nil, err
	}
	return &exc, nil
}

// Reinclude manually lifts an active exclusion while keeping its record.
func (e *Engine) Reinclude(key domain.CandidateKey, operator string, note string) error {
	st, err := e.store.Load()
	if err != nil {
		return err
	}
	now := e.now()
	found := false
	for i := range st.Exclusions {
		if st.Exclusions[i].Key == key && st.Exclusions[i].Active {
			st.Exclusions[i].Active = false
			st.Exclusions[i].ReIncludedAt = now
			st.Exclusions[i].NewEvidence = note
			found = true
		}
	}
	if !found {
		return fmt.Errorf("no active exclusion for %+v", key)
	}
	return e.store.Save(st)
}

// AddRepair stores a completed repair. Repairs are append-only and immutable.
func (e *Engine) AddRepair(rec domain.RepairRecord) error {
	if rec.RecordedAt.IsZero() {
		rec.RecordedAt = e.now()
	}
	if rec.CompletedAt.IsZero() {
		rec.CompletedAt = rec.RecordedAt
	}
	if rec.ID == "" {
		return fmt.Errorf("repair id is required")
	}
	return e.store.AppendRepair(rec)
}

// LatestReport loads the most recent persisted analysis version.
func (e *Engine) LatestReport() (*store.State, domain.AnalysisVersion, error) {
	st, err := e.store.Load()
	if err != nil {
		return nil, domain.AnalysisVersion{}, err
	}
	if len(st.Versions) == 0 {
		return st, domain.AnalysisVersion{}, fmt.Errorf("no analysis has run yet")
	}
	return st, st.Versions[len(st.Versions)-1], nil
}

// Snapshot returns the full persisted state for reporting.
func (e *Engine) Snapshot() (*store.State, error) {
	return e.store.Load()
}
