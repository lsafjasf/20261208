package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"snapstudy/internal/domain"
	"snapstudy/internal/store"
)

// ErrDuplicate is returned when an identical slice version already exists.
var ErrDuplicate = errors.New("slice version already exists")

// Engine orchestrates slices, snapshots, claims and reports.
type Engine struct {
	st  *store.Store
	now func() time.Time
}

func New(st *store.Store) *Engine {
	return &Engine{st: st, now: time.Now}
}

// WithClock injects a clock (used by tests and deterministic mocks).
func (e *Engine) WithClock(clock func() time.Time) *Engine {
	e.now = clock
	return e
}

// AddSlice registers the first version of a new data slice. The source
// is recorded inside the same JSON file as the data and revisions.
func (e *Engine) AddSlice(metric string, win domain.TimeWindow, points []domain.Point, src domain.Source) (*domain.Slice, error) {
	id, err := e.st.NextID("slice")
	if err != nil {
		return nil, err
	}
	now := e.now().UTC()
	sl := &domain.Slice{
		ID:        id,
		Metric:    metric,
		Window:    win,
		Version:   1,
		Points:    clonePoints(points),
		Source:    src,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if _, err := e.st.SaveSlice(sl); err != nil {
		return nil, err
	}
	return sl, nil
}

// AppendSlice creates a new slice version for new samples. New samples
// never backfill old reports: prior versions stay on disk untouched.
func (e *Engine) AppendSlice(prevID string, points []domain.Point, src domain.Source) (*domain.Slice, error) {
	prev, err := e.st.LoadSlice(prevID)
	if err != nil {
		return nil, err
	}
	if prev.Withdrawn {
		return nil, fmt.Errorf("slice %s is withdrawn; start a new slice instead of appending", prevID)
	}
	id, err := e.st.NextID("slice")
	if err != nil {
		return nil, err
	}
	now := e.now().UTC()
	next := &domain.Slice{
		ID:         id,
		Metric:     prev.Metric,
		Window:     prev.Window,
		Version:    prev.Version + 1,
		Points:     nil,
		Source:     src,
		Revisions:  cloneRevisions(prev.Revisions),
		Supersedes: prev.ID,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	merged, err := mergePoints(prev.Points, points)
	if err != nil {
		return nil, err
	}
	next.Points = merged
	if _, err := e.st.SaveSlice(next); err != nil {
		return nil, err
	}
	return next, nil
}

// Withdraw flags a slice deleted. Its file and all history remain so
// past conclusions can still be audited; no re-estimation hides it.
func (e *Engine) Withdraw(id, reason string) error {
	sl, err := e.st.LoadSlice(id)
	if err != nil {
		return err
	}
	sl.Withdrawn = true
	sl.UpdatedAt = e.now().UTC()
	if reason != "" {
		sl.Source.Metadata = withReason(sl.Source.Metadata, reason)
	}
	_, err = e.st.SaveSlice(sl)
	return err
}

// Revise records an append-only manual correction in the slice JSON.
func (e *Engine) Revise(id, author, reason string, at time.Time, newValue float64) (*domain.Revision, error) {
	sl, err := e.st.LoadSlice(id)
	if err != nil {
		return nil, err
	}
	revID, err := e.st.NextID("rev")
	if err != nil {
		return nil, err
	}
	var old *float64
	for _, p := range sl.Points {
		if p.T.Equal(at) {
			v := p.V
			old = &v
			break
		}
	}
	rev := domain.Revision{
		ID: revID, At: e.now().UTC(), Author: author, Reason: reason,
		PointTime: at.UTC(), OldValue: old, NewValue: newValue,
	}
	sl.Revisions = append(sl.Revisions, rev)
	sl.UpdatedAt = e.now().UTC()
	if _, err := e.st.SaveSlice(sl); err != nil {
		return nil, err
	}
	return &rev, nil
}

func clonePoints(in []domain.Point) []domain.Point {
	out := make([]domain.Point, len(in))
	copy(out, in)
	return out
}

func cloneRevisions(in []domain.Revision) []domain.Revision {
	if len(in) == 0 {
		return nil
	}
	out := make([]domain.Revision, len(in))
	copy(out, in)
	return out
}

func mergePoints(existing, extra []domain.Point) ([]domain.Point, error) {
	seen := map[int64]int{}
	out := clonePoints(existing)
	for i, p := range out {
		seen[p.T.UnixNano()] = i
	}
	for _, p := range extra {
		if _, ok := seen[p.T.UnixNano()]; ok {
			return nil, fmt.Errorf("new sample at %s already exists in %s; new samples cannot overwrite old data",
				p.T.Format(time.RFC3339), "slice")
		}
		out = append(out, p)
	}
	return out, nil
}

func withReason(m map[string]string, reason string) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		out[k] = v
	}
	out["withdrawnReason"] = reason
	return out
}

func marshalSlice(sl *domain.Slice) ([]byte, error) {
	return json.MarshalIndent(sl, "", "  ")
}
