// Package clock provides an injectable time source so re-transcription
// timestamps stay deterministic in tests.
package clock

import "time"

// Clock returns the current time.
type Clock interface {
	Now() time.Time
}

// System uses the wall clock.
type System struct{}

// Now implements Clock.
func (System) Now() time.Time { return time.Now() }

// Fixed returns the same instant and can be advanced by tests.
type Fixed struct {
	T time.Time
}

// Now implements Clock.
func (f *Fixed) Now() time.Time { return f.T }

// Add moves the fixed clock forward.
func (f *Fixed) Add(d time.Duration) { f.T = f.T.Add(d) }
