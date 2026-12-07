package engine

import (
	"os"
	"time"

	"snapstudy/internal/domain"
	"snapstudy/internal/store"
)

type scriptedClock struct{ t time.Time }

func mockClock() time.Time {
	return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
}

func newScriptedClock(start time.Time) *scriptedClock {
	return &scriptedClock{t: start}
}

// now advances one hour per call so every entity gets a distinct,
// deterministic timestamp inside the replay.
func (c *scriptedClock) now() time.Time {
	c.t = c.t.Add(time.Hour)
	return c.t
}

// MockPoint is one sample in a scripted replay scenario.
type MockPoint struct {
	OffsetDays int     `json:"offsetDays"`
	Value      float64 `json:"value"`
}

// MockScenario scripts a self-contained conflict replay: an initial
// upward slice, a second sample batch, and a withdrawal step. Everything
// runs against a throwaway directory under the OS temp folder.
type MockScenario struct {
	Name      string      `json:"name"`
	Metric    string      `json:"metric"`
	First     []MockPoint `json:"first"`
	Second    []MockPoint `json:"second"`
	Withdraw  bool        `json:"withdraw"`
	ClockTick string      `json:"clockTick,omitempty"`
}

// ReplayResult captures what the replay observed.
type ReplayResult struct {
	Dir           string          `json:"dir"`
	FirstTrend    domain.Trend    `json:"firstTrend"`
	SecondTrend   domain.Trend    `json:"secondTrend"`
	Conflicts     []ConflictEvent `json:"conflicts"`
	ReportCount   int             `json:"reportCount"`
	Invalidations []string        `json:"invalidations"`
	Problems      []string        `json:"problems"`
}

// ReplayMock executes a scenario locally with deterministic timestamps.
func ReplayMock(sc MockScenario) (*ReplayResult, error) {
	dir, err := os.MkdirTemp("", "snapstudy-mock-*")
	if err != nil {
		return nil, err
	}
	st, err := store.New(dir)
	if err != nil {
		return nil, err
	}

	base := mockClock()
	clock := newScriptedClock(base)
	eng := New(st).WithClock(clock.now)
	win := domain.TimeWindow{Start: base, End: base.AddDate(0, 0, 60)}
	src := domain.Source{Kind: "mock", Locator: sc.Name, FetchedAt: base}

	first, err := eng.AddSlice(sc.Metric, win, toPoints(base, sc.First), src)
	if err != nil {
		return nil, err
	}
	snap1, err := eng.FreezeSnapshot()
	if err != nil {
		return nil, err
	}
	r1, _, err := eng.BuildReport(snap1.ID, "mock v1")
	if err != nil {
		return nil, err
	}

	second, err := eng.AppendSlice(first.ID, toPoints(base, sc.Second), src)
	if err != nil {
		return nil, err
	}
	snap2, err := eng.FreezeSnapshot()
	if err != nil {
		return nil, err
	}
	r2, conflicts, err := eng.BuildReport(snap2.ID, "mock v2")
	if err != nil {
		return nil, err
	}

	result := &ReplayResult{
		Dir:         dir,
		FirstTrend:  Trend(first, win),
		SecondTrend: Trend(second, win),
		Conflicts:   conflicts,
		ReportCount: len(st.ReportHistory()),
	}

	if sc.Withdraw {
		if err := eng.Withdraw(second.ID, "mock withdrawal"); err != nil {
			return nil, err
		}
		snap3, err := eng.FreezeSnapshot()
		if err != nil {
			return nil, err
		}
		invalid, err := eng.InvalidateWithdrawnClaims(snap3)
		if err != nil {
			return nil, err
		}
		result.Invalidations = invalid
		problems, err := eng.VerifySnapshot(snap1.ID)
		if err != nil {
			return nil, err
		}
		result.Problems = problems
	}

	_ = r1
	_ = r2
	return result, nil
}

func toPoints(base time.Time, pts []MockPoint) []domain.Point {
	out := make([]domain.Point, 0, len(pts))
	for _, p := range pts {
		out = append(out, domain.Point{T: base.AddDate(0, 0, p.OffsetDays), V: p.Value})
	}
	return out
}
