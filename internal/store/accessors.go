package store

import (
	"learninganalytics/internal/models"
)

// AppendAccess adds one access-trail entry. The sequence is assigned by the
// store so callers cannot rewrite history.
func (s *JSONStore) AppendAccess(event models.AccessEvent) error {
	events, err := s.ListAccess()
	if err != nil {
		return err
	}
	event.Seq = int64(len(events)) + 1
	return s.appendAll(accessFile, event)
}

// ListAccess returns the full, immutable access trail.
func (s *JSONStore) ListAccess() ([]models.AccessEvent, error) {
	var events []models.AccessEvent
	if err := s.readAll(accessFile, &events); err != nil {
		return nil, err
	}
	return events, nil
}

// DeleteAccess intentionally exists only to reject deletion: the historical
// access trail is never removable.
func (s *JSONStore) DeleteAccess(_ int64) error { return ErrImmutable }

// AppendAuthChange records a permission/authorization change.
func (s *JSONStore) AppendAuthChange(event models.AuthChangeEvent) error {
	events, err := s.ListAuthChanges()
	if err != nil {
		return err
	}
	event.Seq = int64(len(events)) + 1
	return s.appendAll(authFile, event)
}

// ListAuthChanges returns the full authorization-change trail.
func (s *JSONStore) ListAuthChanges() ([]models.AuthChangeEvent, error) {
	var events []models.AuthChangeEvent
	if err := s.readAll(authFile, &events); err != nil {
		return nil, err
	}
	return events, nil
}

// AppendInterval persists one aggregation result (exact or interval-only).
func (s *JSONStore) AppendInterval(result models.IntervalResult) error {
	results, err := s.ListIntervals()
	if err != nil {
		return err
	}
	result.Seq = int64(len(results)) + 1
	return s.appendAll(intervalFile, result)
}

// ListIntervals returns all persisted aggregation results.
func (s *JSONStore) ListIntervals() ([]models.IntervalResult, error) {
	var results []models.IntervalResult
	if err := s.readAll(intervalFile, &results); err != nil {
		return nil, err
	}
	return results, nil
}
