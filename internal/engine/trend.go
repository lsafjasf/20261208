package engine

import (
	"math"
	"slices"

	"snapstudy/internal/domain"
)

// MethodName is the single, named procedure every claim must record.
const MethodName = "ols-slope-v1"

// FlatTolerance is the absolute per-day slope under which a trend is
// reported as flat rather than up/down.
const FlatTolerance = 1e-9

// Trend computes an ordinary-least-squares slope over the slice points
// that fall inside win. Deterministic: input order never changes output.
func Trend(sl *domain.Slice, win domain.TimeWindow) domain.Trend {
	values := effectivePoints(sl)
	inWindow := make([]domain.Point, 0, len(values))
	for _, p := range values {
		if win.Contains(p.T) {
			inWindow = append(inWindow, p)
		}
	}
	slices.SortFunc(inWindow, func(a, b domain.Point) int {
		return a.T.Compare(b.T)
	})
	n := len(inWindow)
	if n < 2 {
		return domain.Trend{Direction: domain.Missing, N: n}
	}

	t0 := inWindow[0].T
	var sumX, sumY, sumXY, sumXX float64
	for _, p := range inWindow {
		x := float64(p.T.Sub(t0).Hours()) / 24
		sumX += x
		sumY += p.V
		sumXY += x * p.V
		sumXX += x * x
	}
	fn := float64(n)
	denom := fn*sumXX - sumX*sumX
	if math.Abs(denom) < 1e-12 {
		return domain.Trend{Direction: domain.Flat, N: n}
	}
	slope := (fn*sumXY - sumX*sumY) / denom
	delta := inWindow[n-1].V - inWindow[0].V
	dir := domain.Flat
	if math.Abs(slope) > FlatTolerance {
		if slope > 0 {
			dir = domain.Up
		} else {
			dir = domain.Down
		}
	}
	return domain.Trend{Direction: dir, Delta: delta, N: n}
}

// effectivePoints applies append-only revisions: the newest revision for
// a timestamp wins, original points otherwise.
func effectivePoints(sl *domain.Slice) []domain.Point {
	latest := map[int64]domain.Revision{}
	for _, rev := range sl.Revisions {
		key := rev.PointTime.UnixNano()
		cur, ok := latest[key]
		if !ok || rev.At.After(cur.At) {
			latest[key] = rev
		}
	}
	out := make([]domain.Point, 0, len(sl.Points)+len(latest))
	seen := map[int64]bool{}
	for _, p := range sl.Points {
		key := p.T.UnixNano()
		seen[key] = true
		if rev, ok := latest[key]; ok {
			out = append(out, domain.Point{T: p.T, V: rev.NewValue})
		} else {
			out = append(out, p)
		}
	}
	for key, rev := range latest {
		if seen[key] {
			continue
		}
		out = append(out, domain.Point{T: rev.PointTime, V: rev.NewValue})
	}
	return out
}
